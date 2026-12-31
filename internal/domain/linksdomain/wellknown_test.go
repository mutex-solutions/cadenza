package linksdomain

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestSharedOriginalOpensInIOSApp(t *testing.T) {
	apps := Apps{AppleAppID: "TEAM.example.app"}
	var association struct {
		AppLinks struct {
			Details []struct {
				Components []map[string]string
			}
		}
	}
	if err := json.Unmarshal(apps.AppleAppSiteAssociation(), &association); err != nil {
		t.Fatal(err)
	}
	for _, detail := range association.AppLinks.Details {
		for _, component := range detail.Components {
			if component["/"] == "/l/*" {
				return
			}
		}
	}
	t.Fatalf("missing /l/* in Universal Links: %v", association.AppLinks.Details)
}

// The reporter of content reads a counter-notice in the browser: the app has no
// such page.
func TestNoAppOpensACounterNotice(t *testing.T) {
	for _, path := range appPaths {
		if ok, err := filepath.Match(path, "/notice/secret"); ok || err != nil {
			t.Errorf("%s opens /notice/secret in the app (%v)", path, err)
		}
	}
}
