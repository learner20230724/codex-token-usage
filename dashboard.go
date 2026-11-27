package main

import "strings"

var dashboardHTML = strings.ReplaceAll(dashboardHead+dashboardStyles+dashboardBody+dashboardAuth+dashboardScripts+dashboardFoot, "__PLUGIN_ID__", pluginID)
