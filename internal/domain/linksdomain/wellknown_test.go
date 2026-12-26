package linksdomain

import (
	"encoding/json"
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
