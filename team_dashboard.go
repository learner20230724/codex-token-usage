package main

import (
	_ "embed"
	"strings"
)

//go:embed team_dashboard.html
var teamDashboardTemplate string

//go:embed team_quota.js
var teamQuotaScript string

//go:embed team_member_editor.js
var teamMemberEditorScript string

var teamUsageHTML = strings.NewReplacer(
	"__TEAM_USAGE_API__", teamUsageAPI,
	"__TEAM_QUOTA_SCRIPT__", strings.ReplaceAll(teamQuotaScript, "__TEAM_QUOTA_API__", teamQuotaAPI),
	"__TEAM_MEMBER_EDITOR_SCRIPT__", strings.ReplaceAll(teamMemberEditorScript, "__TEAM_MEMBERS_API__", teamMembersAPI),
	"__DASHBOARD_AUTH__", dashboardAuth,
).Replace(teamDashboardTemplate)
