package main

import (
	_ "embed"
	"strings"
)

//go:embed team_dashboard.html
var teamDashboardTemplate string

var teamUsageHTML = strings.NewReplacer(
	"__TEAM_USAGE_API__", teamUsageAPI,
	"__DASHBOARD_AUTH__", dashboardAuth,
).Replace(teamDashboardTemplate)
