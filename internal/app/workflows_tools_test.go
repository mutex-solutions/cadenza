package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestToolsAreLocked checks each tool it finds. The workflow must also use
// that copy, and neither directory may silently drop out of the check.
func TestWorkflowsUseTheLockedTools(t *testing.T) {
	for _, c := range []struct{ workflow, job, tool, binary string }{
		{"ci.yml", "web-pages", "wrangler", "WRANGLER=$PWD/node_modules/.bin/wrangler"},
		{"deploy-relay.yml", "relay", "wrangler", "WRANGLER=$PWD/node_modules/.bin/wrangler"},
		{"android-firebase.yml", "distribute", "firebase-tools", ".github/tools/firebase-tools/node_modules/.bin/firebase appdistribution:distribute"},
	} {
		t.Run(c.workflow, func(t *testing.T) {
			dir := ".github/tools/" + c.tool
			if _, err := os.Stat(filepath.Join("../..", dir, "package-lock.json")); err != nil {
				t.Fatal(err)
			}
			requireAll(t, c.job, workflowJobs(t, c.workflow)[c.job],
				"working-directory: "+dir, "npm ci --ignore-scripts", c.binary)
		})
	}
}

// firebase-tools 15 asks for tar 7, whose known holes are closed only in 8:
// package.json overrides it, and the lock file must not bring 7 back.
func TestFirebaseToolsComeWithTheFixedTar(t *testing.T) {
	body, err := os.ReadFile("../../.github/tools/firebase-tools/package-lock.json")
	if err != nil {
		t.Fatal(err)
	}
	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(body, &lock); err != nil {
		t.Fatal(err)
	}
	found := false
	for path, p := range lock.Packages {
		if path != "node_modules/tar" && !strings.HasSuffix(path, "/node_modules/tar") {
			continue
		}
		found = true
		if major, _, _ := strings.Cut(p.Version, "."); len(major) == 1 && major < "8" {
			t.Errorf("%s is tar %s, want 8 or later", path, p.Version)
		}
	}
	if !found {
		t.Error("the lock file has no tar: is this test still needed?")
	}
}
