package main

import (
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// ConfigurationReference renders docs/reference/configuration.md from the
// server's app.EnvVars and the CLI's spec.CLIEnv.
func ConfigurationReference() string {
	var b strings.Builder
	b.WriteString("Every environment variable the server and the `cadenza` CLI read. The server reads its settings once " +
		"at start-up; restart it after a change. A blank value counts as unset. " +
		"A setting that is `on` or `off` also takes " + strings.Join(app.SwitchWords(true)[1:], ", ") + " and " +
		strings.Join(app.SwitchWords(false)[1:], ", ") + ". One that says `1` is switched on by 1 alone.\n\n")
	b.WriteString("**Mode** says where a setting matters: in either mode, or only in Public mode " +
		"([Modes](" + siteURL + "concepts/modes/)).\n")
	var groups []string
	for _, v := range shownServerVars() {
		if !slices.Contains(groups, v.Group) {
			groups = append(groups, v.Group)
		}
	}
	for _, g := range groups {
		var rows [][]string
		for _, v := range shownServerVars() {
			if v.Group == g {
				rows = append(rows, []string{code(v.Name), shownDefault(v), v.Mode, v.About})
			}
		}
		b.WriteString("\n## " + g + "\n\n" + table([]string{"Variable", "Default", "Mode", "What it does"}, rows))
	}
	b.WriteString("\n## Agent CLI\n\nThe `cadenza` CLI reads these on the machines where agents work.\n\n")
	var rows [][]string
	for _, v := range shownCLIVars() {
		rows = append(rows, []string{code(v.Name), v.About})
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

// shownServerVars are the server's variables without the hidden ones, which
// switch on unfinished work.
func shownServerVars() []app.EnvVar {
	return slices.DeleteFunc(slices.Clone(app.EnvVars), func(v app.EnvVar) bool { return v.Hidden })
}

// shownCLIVars are the CLI's variables without the hidden ones.
func shownCLIVars() []spec.EnvVar {
	return slices.DeleteFunc(slices.Clone(spec.CLIEnv), func(v spec.EnvVar) bool { return v.Hidden })
}
