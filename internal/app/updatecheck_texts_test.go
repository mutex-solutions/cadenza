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
	"docs/update-check.md":            "It is **on by default** from v0.3.7, and the first request leaves **a day after the server first starts**",
	"PRIVACY.md":                      "The first one leaves a day after the server first starts",
	"README.md":                       "It begins a day\nafter the first start",
	"SECURITY.md":                     "once a day, from a day after\n  its first start",
	"CHANGELOG.md":                    "The first request leaves a day after the new version first starts.",
	"deploy/compose/README.md":        "From a day after its first start the server asks",
	"deploy/docker-compose.yml":       "From a day after its first start the server asks",
	"deploy/compose/up.sh":            "Update check: once a day, from a day after this version first starts",
	"install-server.sh":               "Update check: once a day, from a day after this version first starts",
	"scripts/gen-formula.sh":          "from a day after its first start the server asks",
	"docs/reference/configuration.md": "Once a day, from a day after its first start",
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
