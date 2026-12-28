//go:build unix

package keys

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/devtools/keymarker"
)

// The search sees a key that goes to the server in a header, not only one in
// an address or a body.
func TestTheSearchSeesTheHeadersOfACall(t *testing.T) {
	w := onSQLite(t)
	q, err := http.NewRequestWithContext(t.Context(), http.MethodGet, w.front.URL+"/healthz", nil)
	if err != nil {
		t.Fatal(err)
	}
	q.Header.Set("X-Leak", theKey)
	res, err := w.front.Client().Do(q)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	m, err := keymarker.New(theKey)
	if err != nil {
		t.Fatal(err)
	}
	if found, _, err := m.Files(w.dir); err != nil || len(found) == 0 {
		t.Errorf("a key in a header to the server is not found, %v", err)
	}
	w.write("said/wire", "") // else the search at the end finds it too
}

// What the helper would put into the folder for temporary files lies below the
// world's folder, where the search looks.
func TestTheHelpersTemporaryFilesAreLookedThrough(t *testing.T) {
	w := onSQLite(t)
	c := &computer{world: w, name: "studio", dir: w.at("studio")}
	for _, line := range c.helperEnv() {
		if dir, ok := strings.CutPrefix(line, "TMPDIR="); ok {
			if in, err := filepath.Rel(w.dir, dir); err == nil && filepath.IsLocal(in) {
				return
			}
		}
	}
	t.Error("the helper's temporary files go to the shared folder, where nobody looks for the key")
}
