package main

import (
	"os/exec"
	"strings"
	"testing"
)

// The Go linker leaves out methods nothing calls, unless the program looks
// methods up by name while it runs; then it keeps every method of every
// package. text/template does that lookup (html/template is built on it),
// and linking it made the server about 8 MB bigger. Pages the server writes
// are written by hand instead (internal/adapters/publicpage/page.go).
func TestServerLinksNoTemplateEngine(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-tags", "nodynamic,nopgxregisterdefaulttypes", ".").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	for _, pkg := range strings.Fields(string(out)) {
		if pkg == "text/template" || pkg == "html/template" {
			t.Errorf("the server links %s, which makes the binary about 8 MB bigger: "+
				"run `go list -deps -f '{{.ImportPath}}: {{.Imports}}' ./cmd/cadenza-server | grep %s` to see what imports it", pkg, pkg)
		}
	}
}
