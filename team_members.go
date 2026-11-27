package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

var teamMembersMu sync.Mutex

var teamMemberIDSecret = sync.OnceValues(func() ([32]byte, error) {
	var secret [32]byte
	_, err := rand.Read(secret[:])
	return secret, err
})

type teamMemberEditorRow struct {
	ID  string `json:"id"`
	Key string `json:"key"`
	teamKeyAssignment
}

type teamMemberEditor struct {
	Revision string                `json:"revision"`
	Keys     []teamMemberEditorRow `json:"keys"`
}

type teamMemberUpdate struct {
	ID string `json:"id"`
	teamKeyAssignment
}

func handleTeamMembers(req managementRequest) managementResponse {
	if req.Method != http.MethodGet && req.Method != http.MethodPost {
		return jsonResponse(http.StatusMethodNotAllowed, map[string]string{"error": "method_not_allowed"})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, _, err := globalStore.open(ctx)
	if err != nil {
		return teamMembersError(http.StatusInternalServerError, "team_members_failed")
	}
	secret, err := teamMemberIDSecret()
	if err != nil {
		return teamMembersError(http.StatusInternalServerError, "team_members_failed")
	}

	teamMembersMu.Lock()
	defer teamMembersMu.Unlock()
	assignments, err := readTeamAssignments()
	if err != nil {
		return teamMembersError(http.StatusInternalServerError, "invalid_team_members")
	}
	keys, err := teamMemberKeys(ctx, db, assignments)
	if err != nil {
		return teamMembersError(http.StatusInternalServerError, "team_members_failed")
	}
	editor := makeTeamMemberEditor(secret, keys, assignments)
	if req.Method == http.MethodGet {
		return jsonResponse(http.StatusOK, editor)
	}
	var update struct {
		Revision string             `json:"revision"`
		Changes  []teamMemberUpdate `json:"changes"`
	}
	if len(req.Body) > 1<<20 || json.Unmarshal(req.Body, &update) != nil ||
		len(update.Changes) == 0 || len(update.Changes) > len(keys) {
		return teamMembersError(http.StatusBadRequest, "invalid_member_update")
	}
	if update.Revision != editor.Revision {
		return teamMembersError(http.StatusConflict, "member_revision_changed")
	}

	byID := make(map[string]string, len(keys))
	for i, row := range editor.Keys {
		byID[row.ID] = keys[i]
	}
	if assignments == nil {
		assignments = make(map[string]teamKeyAssignment)
	}
	for _, change := range update.Changes {
		rawKey, ok := byID[change.ID]
		if !ok {
			return teamMembersError(http.StatusBadRequest, "invalid_member_update")
		}
		delete(byID, change.ID)
		value := teamKeyAssignment{Member: strings.TrimSpace(change.Member), Label: strings.TrimSpace(change.Label)}
		if !validTeamDisplayText(value.Member, keys) || !validTeamDisplayText(value.Label, keys) {
			return teamMembersError(http.StatusBadRequest, "invalid_member_text")
		}
		if value.Member == "" && value.Label == "" {
			delete(assignments, rawKey)
		} else {
			assignments[rawKey] = value
		}
	}
	if err := writeTeamAssignments(assignments); err != nil {
		return teamMembersError(http.StatusInternalServerError, "team_members_failed")
	}
	return jsonResponse(http.StatusOK, map[string]bool{"saved": true})
}

func teamMembersError(status int, code string) managementResponse {
	return jsonResponse(status, map[string]string{"error": code})
}

func teamMemberKeys(ctx context.Context, db *sql.DB, assignments map[string]teamKeyAssignment) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT api_key FROM usage_events WHERE api_key <> '' AND `+usageScopeSQL("codex"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := make(map[string]struct{}, len(assignments))
	for key := range assignments {
		all[key] = struct{}{}
	}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		all[key] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(all))
	for key := range all {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys, nil
}

func teamMemberMAC(secret [32]byte, scope, value string) string {
	mac := hmac.New(sha256.New, secret[:])
	_, _ = mac.Write([]byte(scope + "\x00" + value))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func makeTeamMemberEditor(secret [32]byte, keys []string, assignments map[string]teamKeyAssignment) teamMemberEditor {
	raw, _ := json.Marshal(assignments)
	editor := teamMemberEditor{
		Revision: teamMemberMAC(secret, "assignments", string(raw)),
		Keys:     make([]teamMemberEditorRow, 0, len(keys)),
	}
	maskCounts := make(map[string]int)
	for _, key := range keys {
		mask := maskExportCredential(key)
		maskCounts[mask]++
		editor.Keys = append(editor.Keys, teamMemberEditorRow{
			ID: teamMemberMAC(secret, "key", key), Key: mask, teamKeyAssignment: assignments[key],
		})
	}
	maskNumbers := make(map[string]int)
	for i := range editor.Keys {
		row := &editor.Keys[i]
		if maskCounts[row.Key] > 1 {
			maskNumbers[row.Key]++
			row.Key += " #" + strconv.Itoa(maskNumbers[row.Key])
		}
	}
	return editor
}

func validTeamDisplayText(value string, rawKeys []string) bool {
	if utf8.RuneCountInString(value) > 80 || strings.ContainsFunc(value, unicode.IsControl) {
		return false
	}
	for _, key := range rawKeys {
		if value == key || (len(key) >= 12 && strings.Contains(value, key)) {
			return false
		}
	}
	return true
}

func writeTeamAssignments(assignments map[string]teamKeyAssignment) error {
	dir, err := pluginDataDir()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(assignments, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".team-members-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(append(data, '\n')); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, teamMembersFile))
}
