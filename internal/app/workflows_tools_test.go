package app

import (
	"os"
	"path/filepath"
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
