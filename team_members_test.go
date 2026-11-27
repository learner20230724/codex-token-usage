package main

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

func testCPATeamMemberEditor(t *testing.T, assignmentPath string, request func(string, string, string, string) ([]byte, int, error)) {
	t.Helper()
	const (
		rawKey           = "fixture-client-key-not-visible"
		managementSecret = "fixture-management-secret"
	)
	initial, err := json.Marshal(map[string]teamKeyAssignment{rawKey: {Member: "成员甲"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(assignmentPath, initial, 0600); err != nil {
		t.Fatal(err)
	}
	raw, status, err := request(http.MethodGet, teamMembersAPI, managementSecret, "")
	var editor teamMemberEditor
	if err != nil || status != http.StatusOK || json.Unmarshal(raw, &editor) != nil ||
		len(editor.Keys) != 1 || editor.Keys[0].Member != "成员甲" || strings.Contains(string(raw), rawKey) {
		t.Fatalf("read masked member editor: HTTP %d, %v", status, err)
	}
	save := func(member, label string) int {
		payload, marshalErr := json.Marshal(map[string]any{
			"revision": editor.Revision, "changes": []teamMemberUpdate{
				{ID: editor.Keys[0].ID, teamKeyAssignment: teamKeyAssignment{Member: member, Label: label}},
			},
		})
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		_, status, err := request(http.MethodPost, teamMembersAPI, managementSecret, string(payload))
		if err != nil {
			t.Fatal(err)
		}
		return status
	}
	if status := save(rawKey, ""); status != http.StatusBadRequest {
		t.Fatalf("raw key accepted as member name: HTTP %d", status)
	}
	if status := save("成员乙", "桌面"); status != http.StatusOK {
		t.Fatalf("save member: HTTP %d", status)
	}
	if status := save("成员丙", ""); status != http.StatusConflict {
		t.Fatalf("stale editor changed assignments: HTTP %d", status)
	}
	stored, err := os.ReadFile(assignmentPath)
	var assignments map[string]teamKeyAssignment
	if err != nil || json.Unmarshal(stored, &assignments) != nil || len(assignments) != 1 ||
		assignments[rawKey] != (teamKeyAssignment{Member: "成员乙", Label: "桌面"}) {
		t.Fatal("expected updated names to persist against the existing key")
	}
}
