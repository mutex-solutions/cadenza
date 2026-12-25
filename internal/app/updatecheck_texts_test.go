package app

import (
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// The texts outside the web app that say the update check begins by itself.
// Whoever changes account.UpdateCheckDefaultOn finds here what to rewrite.
var updateCheckTexts = map[string]string{
	"docs/update-check.md":            "It is **on by default** from v0.3.8",
	"PRIVACY.md":                      "The first\none leaves after the server's first whole day of running",
	"README.md":                       "It begins after the\nfirst whole day of running",
	"SECURITY.md":                     "once a day, after its\n  first whole day of running",
	"CHANGELOG.md":                    "The first request leaves after the first whole day of running with the new version.",
	"deploy/compose/README.md":        "After its first whole day of running the server asks",
	"deploy/docker-compose.yml":       "After its first whole day of running the server asks",
	"deploy/compose/up.sh":            "Update check: once a day, after its first whole day of running",
	"install-server.sh":               "Update check: once a day, after its first whole day of running",
	"scripts/gen-formula.sh":          "after its first whole day of running the server asks",
	"docs/reference/configuration.md": "Once a day, after its first whole day of running",
}

// One constant decides whether the check is on by default, and the texts say
// what it decides.
func TestUpdateCheckDefaultIsWhatTheTextsSay(t *testing.T) {
	if (Config{}).accountConfig().UpdateCheckAsks == account.UpdateCheckDefaultOn {
		t.Error("the server does not follow account.UpdateCheckDefaultOn")
	}
	for file, begins := range updateCheckTexts {
		body, err := os.ReadFile("../../" + file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(body), begins) != account.UpdateCheckDefaultOn {
			t.Errorf("on by default is %v, but %s says otherwise, or in other words: %q", account.UpdateCheckDefaultOn, file, begins)
		}
	}
}
