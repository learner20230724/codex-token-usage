package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTeamUsageGroupsClientKeys(t *testing.T) {
	db := newProtectionTestDB(t)
	now := time.Now()
	first := "fixture-member-a-one-1234"
	second := "fixture-member-a-two-1234"
	third := "fixture-member-b-5678"
	unknown := "fixture-unassigned-9876"
	for _, event := range []struct {
		key, provider, authType string
		offset                  time.Duration
		tokens                  int64
	}{
		{first, "codex", "oauth", -time.Hour, 200},
		{first, "codex", "oauth", -2 * time.Hour, 100},
		{second, "codex", "oauth", -time.Hour, 70},
		{third, "codex", "oauth", -time.Hour, 120},
		{unknown, "codex", "oauth", -time.Hour, 10},
		{"", "codex", "oauth", -time.Hour, 5},
		{first, "codex", "oauth", -36 * time.Hour, 700},
		{first, "codex", "api-key", -time.Hour, 900},
		{first, "claude", "oauth", -time.Hour, 1000},
		{first, "codex", "oauth", time.Hour, 1000},
	} {
		_, err := db.Exec(`INSERT INTO usage_events (requested_at, api_key, auth_id, provider, auth_type, input_tokens, output_tokens, total_tokens)
VALUES (?, ?, 'oauth-account', ?, ?, ?, 1, ?)`, now.Add(event.offset).Unix(), event.key, event.provider, event.authType, event.tokens-1, event.tokens)
		if err != nil {
			t.Fatal(err)
		}
	}
	assignments := map[string]teamKeyAssignment{
		first: {Member: "成员甲", Label: "电脑"}, second: {Member: "成员甲", Label: "笔记本"},
		third: {Member: "成员乙"},
	}
	report, err := queryTeamUsage(context.Background(), db, "24h", now, assignments)
	if err != nil {
		t.Fatal(err)
	}
	if report.Totals != (teamUsageTotals{Requests: 6, InputTokens: 499, OutputTokens: 6, TotalTokens: 505}) {
		t.Fatalf("unexpected totals: %+v", report.Totals)
	}
	if len(report.Members) != 3 || report.Members[0].Member != "成员甲" || report.Members[0].TotalTokens != 370 ||
		report.Members[1].TotalTokens != 120 || report.Members[2].TotalTokens != 15 {
		t.Fatalf("unexpected members: %+v", report.Members)
	}
	if len(report.Keys) != 5 || report.Keys[0].Key != "****1234 #1" || report.Keys[2].Key != "****1234 #2" ||
		report.Keys[0].Requests != 2 || report.Keys[2].TotalTokens != 70 {
		t.Fatalf("unexpected key rows: %+v", report.Keys)
	}
	body, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{first, second, third, unknown} {
		if strings.Contains(string(body), key) {
			t.Fatal("unmasked key in team report")
		}
	}
	report, err = queryTeamUsage(context.Background(), db, "7d", now, nil)
	if err != nil || report.Totals.TotalTokens != 1205 || len(report.Members) != 1 || report.Members[0].Member != "" {
		t.Fatalf("unexpected seven-day report: %+v, %v", report, err)
	}
}

func TestTeamQuotaWindowsIgnoreExpiredQuota(t *testing.T) {
	db := newProtectionTestDB(t)
	now := time.Now().Truncate(time.Second)
	observed := now.Add(-time.Hour).Unix()
	reset := now.Add(time.Hour).Unix()
	_, err := db.Exec(`INSERT INTO usage_events (requested_at, auth_id, primary_used_percent, primary_reset_at, secondary_used_percent, secondary_reset_at)
VALUES (?, 'fixture-account', 100, ?, 25, ?)`, observed, reset, now.Add(-time.Minute).Unix())
	if err != nil {
		t.Fatal(err)
	}
	windows := readTeamQuotaWindows(context.Background(), db, accountRow{AuthID: "fixture-account"}, now.Add(-24*time.Hour).Unix(), now.Unix())
	if len(windows) != 1 || windows[0].Kind != "primary" || windows[0].ObservedAt != observed || windows[0].ResetAt != reset ||
		windows[0].RemainingPercent == nil || *windows[0].RemainingPercent != 0 {
		t.Fatalf("unexpected quota windows: %+v", windows)
	}
	windows = readTeamQuotaWindows(context.Background(), db, accountRow{AuthID: "another-account"}, 0, now.Unix())
	if len(windows) != 0 {
		t.Fatalf("unexpected quota for another account: %+v", windows)
	}
}

func TestTeamAssignmentsRejectCredentialAsDisplayName(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CPA_TOKEN_USAGE_DIR", dir)
	if assignments, err := readTeamAssignments(); err != nil || len(assignments) != 0 {
		t.Fatalf("missing assignment file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, teamMembersFile), []byte(`{"fixture-client":{"member":"fixture-client"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readTeamAssignments(); err == nil {
		t.Fatal("credential accepted as display name")
	}
}
