//go:build unix

package keys

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A person lets npm install a private package with a key that nobody but them,
// the helper and the registry ever has.
func TestNpmInstallsAPrivatePackageWithAKey(t *testing.T) {
	onDatabases(t, func(t *testing.T, w *world) {
		d := w.device("browser", w.owner)
		c := w.allowed("studio", d)
		c.write("studio/work/package.json", `{"dependencies":{"`+packageName+`":"1.0.0"}}`)
		c.write("studio/work/.npmrc", "noproxy="+registryName+"\nignore-scripts=false\n")
		u := c.use("npm", "install", "--no-audit", "--no-fund", "--ignore-scripts=true")
		s := d.do("card", does{"id": u.id})
		if s.Step != "open" || s.Face == nil || s.Face.Name != "studio" || s.Face.Address != registryName || s.Face.Label != "npm token" || s.Warning != "" ||
			strings.Join(s.Face.Says, ", ") != "claude-code, install the parts, read private packages" {
			t.Fatalf("the card: %s", s.all())
		}
		d.send(u.id)
		u.ends(0, "last reply 200")
		c.hasThePackage()
		row := w.closed(u.id, "exit")
		if row.Uses < 2 || row.Status != http.StatusOK || row.LastReportMissing || !row.Mine {
			t.Errorf("what the server knows: %+v", row)
		}
		w.registryGotTheKey()
		d.seesTheReceipt(u.id)
		w.nothingOpen()
	})
}

func (c *computer) hasThePackage() {
	c.Helper()
	if b, err := os.ReadFile(c.in("work/node_modules/" + packageName + "/index.js")); string(b) != packageText { //nolint:gosec // the test's own folder
		c.Errorf("the package: %q, %v", b, err)
	}
	if ran, _ := filepath.Glob(c.in("work/ran-a-script")); len(ran) != 0 {
		c.Error("a script of the package ran")
	}
}

func (w *world) registryGotTheKey() {
	w.Helper()
	for _, q := range w.registry.requests() {
		if q.Host != registryName || q.Header.Get("Authorization") != "Bearer "+theKey {
			w.Errorf("the registry got %s %s, host %s, with other words than the key", q.Method, q.URL, q.Host)
		}
	}
}

func (d *device) seesTheReceipt(id string) {
	d.w.Helper()
	r := d.do("receipt", does{"id": id})
	if r.Title != "Ended" || r.line("Computer") != "studio" || !strings.Contains(r.line("Use"), "last reply 200") || r.Warning != "" {
		d.w.Errorf("the receipt: %s", r.all())
	}
}
