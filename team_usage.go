package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	teamUsageAPI      = "/v0/management/plugins/" + pluginID + "/team-usage"
	teamQuotaAPI      = "/v0/management/plugins/" + pluginID + "/team-quota"
	teamMembersAPI    = "/v0/management/plugins/" + pluginID + "/team-members"
	teamUsageResource = "/v0/resource/plugins/" + pluginID + "/team-usage"
	teamMembersFile   = "team-members.json"
)

type teamKeyAssignment struct {
	Member string `json:"member"`
	Label  string `json:"label"`
}

type teamUsageTotals struct {
	Requests     int64 `json:"requests"`
	Failed       int64 `json:"failed"`
	InputTokens  int64 `json:"input_tokens"`
	OutputTokens int64 `json:"output_tokens"`
	TotalTokens  int64 `json:"total_tokens"`
}

func (totals *teamUsageTotals) add(row teamUsageTotals) {
	totals.Requests += row.Requests
	totals.Failed += row.Failed
	totals.InputTokens += row.InputTokens
	totals.OutputTokens += row.OutputTokens
	totals.TotalTokens += row.TotalTokens
}

type teamKeyUsage struct {
	Member string `json:"member"`
	Key    string `json:"key"`
	Label  string `json:"label,omitempty"`
	teamUsageTotals
}

type teamMemberUsage struct {
	Member string `json:"member"`
	teamUsageTotals
}

type teamQuotaWindow struct {
	Kind             string   `json:"kind"`
	DurationSeconds  int64    `json:"duration_seconds,omitempty"`
	RemainingPercent *float64 `json:"remaining_percent,omitempty"`
	ResetAt          int64    `json:"reset_at,omitempty"`
	ObservedAt       int64    `json:"observed_at"`
}

type teamUsageReport struct {
	Window      string            `json:"window"`
	GeneratedAt int64             `json:"generated_at"`
	Totals      teamUsageTotals   `json:"totals"`
	Members     []teamMemberUsage `json:"members"`
	Keys        []teamKeyUsage    `json:"keys"`
}

func handleTeamUsage(req managementRequest) managementResponse {
	if req.Method != http.MethodGet {
		return jsonResponse(http.StatusMethodNotAllowed, map[string]string{"error": "method_not_allowed"})
	}
	assignments, err := readTeamAssignments()
	if err != nil {
		return jsonResponse(http.StatusInternalServerError, map[string]string{"error": "invalid_team_members"})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, _, err := globalStore.open(ctx)
	if err == nil {
		now := time.Now()
		report, queryErr := queryTeamUsage(ctx, db, firstQuery(req.Query, "window", "7d"), now, assignments)
		if queryErr == nil {
			return jsonResponse(http.StatusOK, report)
		}
	}
	return jsonResponse(http.StatusInternalServerError, map[string]string{"error": "team_usage_failed"})
}

func readTeamAssignments() (map[string]teamKeyAssignment, error) {
	dir, err := pluginDataDir()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, teamMembersFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var assignments map[string]teamKeyAssignment
	if err := json.Unmarshal(data, &assignments); err != nil {
		return nil, err
	}
	for key, assignment := range assignments {
		assignment.Member = strings.TrimSpace(assignment.Member)
		assignment.Label = strings.TrimSpace(assignment.Label)
		if key == "" || key != strings.TrimSpace(key) || (assignment.Member == "" && assignment.Label == "") {
			return nil, errors.New("invalid team member assignment")
		}
		// Configured display text must never publish a configured key verbatim.
		if _, exposed := assignments[assignment.Member]; exposed {
			return nil, errors.New("invalid team member name")
		}
		if _, exposed := assignments[assignment.Label]; exposed {
			return nil, errors.New("invalid team key label")
		}
		assignments[key] = assignment
	}
	return assignments, nil
}

func queryTeamUsage(ctx context.Context, db *sql.DB, window string, now time.Time, assignments map[string]teamKeyAssignment) (teamUsageReport, error) {
	since, label := windowStartAt(window, now)
	report := teamUsageReport{
		Window: label, GeneratedAt: now.Unix(),
		Members: []teamMemberUsage{}, Keys: []teamKeyUsage{},
	}
	rows, err := db.QueryContext(ctx, `
SELECT api_key, COUNT(*), COALESCE(SUM(failed),0), COALESCE(SUM(input_tokens),0),
       COALESCE(SUM(output_tokens),0), COALESCE(SUM(total_tokens),0)
FROM usage_events
WHERE requested_at BETWEEN ? AND ? AND `+usageScopeSQL("codex")+`
GROUP BY api_key
ORDER BY api_key`, since, now.Unix())
	if err != nil {
		return report, err
	}
	defer rows.Close()
	memberTotals := make(map[string]teamUsageTotals)
	maskedCounts := make(map[string]int)
	for rows.Next() {
		var rawKey string
		var key teamKeyUsage
		if err := rows.Scan(&rawKey, &key.Requests, &key.Failed, &key.InputTokens, &key.OutputTokens, &key.TotalTokens); err != nil {
			return report, err
		}
		assignment := assignments[rawKey]
		key.Member = assignment.Member
		key.Label = assignment.Label
		key.Key = maskExportCredential(rawKey)
		maskedCounts[key.Key]++
		report.Keys = append(report.Keys, key)
		totals := memberTotals[key.Member]
		totals.add(key.teamUsageTotals)
		memberTotals[key.Member] = totals
		report.Totals.add(key.teamUsageTotals)
	}
	if err := rows.Err(); err != nil {
		return report, err
	}
	keyNumbers := make(map[string]int)
	for i := range report.Keys {
		key := &report.Keys[i]
		if maskedCounts[key.Key] > 1 {
			keyNumbers[key.Key]++
			key.Key += " #" + strconv.Itoa(keyNumbers[key.Key])
		}
	}
	sort.SliceStable(report.Keys, func(i, j int) bool {
		left, right := report.Keys[i], report.Keys[j]
		if left.TotalTokens != right.TotalTokens {
			return left.TotalTokens > right.TotalTokens
		}
		return left.Requests > right.Requests
	})
	for member, totals := range memberTotals {
		report.Members = append(report.Members, teamMemberUsage{Member: member, teamUsageTotals: totals})
	}
	sort.Slice(report.Members, func(i, j int) bool {
		left, right := report.Members[i], report.Members[j]
		if left.TotalTokens != right.TotalTokens {
			return left.TotalTokens > right.TotalTokens
		}
		if left.Requests != right.Requests {
			return left.Requests > right.Requests
		}
		return left.Member < right.Member
	})
	return report, nil
}

type teamQuotaReport struct {
	State     string            `json:"state"`
	AuthIndex string            `json:"auth_index,omitempty"`
	AccountID string            `json:"account_id,omitempty"`
	PlanType  string            `json:"plan_type,omitempty"`
	Windows   []teamQuotaWindow `json:"windows"`
}

func handleTeamQuota(req managementRequest) managementResponse {
	if req.Method != http.MethodGet {
		return jsonResponse(http.StatusMethodNotAllowed, map[string]string{"error": "method_not_allowed"})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, _, err := globalStore.open(ctx)
	if err == nil {
		report, queryErr := readTeamQuota(ctx, db, time.Now())
		if queryErr == nil {
			return jsonResponse(http.StatusOK, report)
		}
	}
	return jsonResponse(http.StatusInternalServerError, map[string]string{"error": "team_quota_failed"})
}

func readTeamQuota(ctx context.Context, db *sql.DB, now time.Time) (teamQuotaReport, error) {
	report := teamQuotaReport{State: "unavailable", Windows: []teamQuotaWindow{}}
	since := now.Add(-35 * 24 * time.Hour).Unix()
	accounts, err := queryAccounts(ctx, db, since, -1, "codex")
	if err != nil {
		return report, err
	}
	configured := readConfiguredAuthAccounts()
	accounts = filterCurrentConfiguredAccounts(mergeConfiguredAccounts(accounts, configured), configured, globalCodexAuthSource.authoritative())
	active := accounts[:0]
	for _, account := range accounts {
		if !account.Disabled && !account.Expired && !account.RuntimeUnavailable {
			active = append(active, account)
		}
	}
	switch len(active) {
	case 0:
		return report, nil
	case 1:
		account := active[0]
		report.State = "available"
		report.PlanType = account.PlanType
		report.Windows = readTeamQuotaWindows(ctx, db, account, since, now.Unix())
		// Only a current host credential can be used for the read-only gateway calls.
		if current, ok := matchCodexHostAuthInventoryExact(invalidAuthRow{
			AuthIndex: account.AuthIndex, AuthID: account.AuthID, AuthFile: account.AuthFile,
			AuthSourceKind: account.AuthSourceKind,
		}, configured); ok && current.RuntimeRegistered {
			report.AuthIndex = current.AuthIndex
			report.AccountID = current.ChatGPTAccountID
		}
	default:
		report.State = "multiple_accounts"
	}
	return report, ctx.Err()
}

func readTeamQuotaWindows(ctx context.Context, db *sql.DB, account accountRow, since, now int64) []teamQuotaWindow {
	windows := make([]teamQuotaWindow, 0, 2)
	for _, kind := range []string{"primary", "secondary"} {
		snapshot := queryLatestAccountWindowQuota(ctx, db, account, since, kind)
		if snapshot.Presence == quotaWindowAbsent || snapshot.ObservedAt <= 0 || snapshot.ObservedAt > now {
			continue
		}
		window := teamQuotaWindow{Kind: kind, ObservedAt: snapshot.ObservedAt}
		if snapshot.LimitWindowSeconds.Valid && snapshot.LimitWindowSeconds.Int64 > 0 {
			window.DurationSeconds = snapshot.LimitWindowSeconds.Int64
		}
		if snapshot.ResetAt.Valid && snapshot.ResetAt.Int64 > now {
			window.ResetAt = snapshot.ResetAt.Int64
		}
		// Once a known reset has passed, the old percentage is no longer current.
		if snapshot.Percent.Valid && snapshot.Percent.Float64 >= 0 && snapshot.Percent.Float64 <= 100 &&
			(window.ResetAt > 0 || (!snapshot.ResetAt.Valid && now-snapshot.ObservedAt < int64((24*time.Hour)/time.Second))) {
			remaining := 100 - snapshot.Percent.Float64
			window.RemainingPercent = &remaining
		}
		if window.RemainingPercent != nil || window.ResetAt > 0 {
			windows = append(windows, window)
		}
	}
	return windows
}
