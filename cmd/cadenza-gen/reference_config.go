package main

import (
	"strings"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// ConfigurationReference renders docs/reference/configuration.md from the
// server's app.EnvVars and the CLI's spec.CLIEnv.
func ConfigurationReference() string {
	var b strings.Builder
	b.WriteString("Every environment variable the server and the `cadenza` CLI read. The server reads its settings once " +
		"at start-up; restart it after a change. A blank value counts as unset.\n\n")
	b.WriteString("**Mode** says where a setting matters: in either mode, or only in Public mode " +
		"([Modes](" + siteURL + "concepts/modes/)).\n")
	var groups []string
	for _, v := range app.EnvVars {
		if len(groups) == 0 || groups[len(groups)-1] != v.Group {
			groups = append(groups, v.Group)
		}
	}
	for _, g := range groups {
		var rows [][]string
		for _, v := range app.EnvVars {
			if v.Group == g {
				rows = append(rows, []string{code(v.Name), shownDefault(v), v.Mode, v.About})
			}
		}
		b.WriteString("\n## " + g + "\n\n" + table([]string{"Variable", "Default", "Mode", "What it does"}, rows))
	}
	b.WriteString("\n## Agent CLI\n\nThe `cadenza` CLI reads these on the machines where agents work.\n\n")
	rows := make([][]string, len(spec.CLIEnv))
	for i, v := range spec.CLIEnv {
		rows[i] = []string{code(v.Name), v.About}
	}
	b.WriteString(table([]string{"Variable", "What it does"}, rows))
	return page("Configuration", "Every CADENZA_* environment variable the server and the CLI read, with defaults, generated from the code.", b.String())
}

// shownDefault is the default as the reference shows it.
func shownDefault(v app.EnvVar) string {
	switch {
	case v.Shown != "":
		return v.Shown
	case v.Default != "":
		return code(v.Default)
	default:
		return ""
	}
}
