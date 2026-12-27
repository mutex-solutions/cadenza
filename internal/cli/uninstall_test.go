package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// install.sh --uninstall --purge deletes the CLI's config folder by a list of
// names: everything a paired CLI that posted and ran setup keeps is on it.
func TestUninstallKnowsWhatTheCLIWrites(t *testing.T) {
	script, err := os.ReadFile("../../install.sh")
	must(t, err)
	_, rest, _ := strings.Cut(string(script), "cat <<'LIST'\n")
	list, _, ok := strings.Cut(rest, "\nLIST\n")
	if !ok {
		t.Fatal("install.sh has no list of the CLI's files")
	}
	w := newWorld(t)
	w.login()
	w.writeFile("a.md", []byte("# A\n\ntext\n"))
	w.mustRun("post", "a.md", "--title", "A")
	w.mustRun("setup")
	entries, err := os.ReadDir(filepath.Join(w.dir, "config"))
	must(t, err)
	if len(entries) < 7 {
		t.Errorf("the CLI wrote only %v", entries)
	}
	known := regexp.MustCompile("^(" + strings.ReplaceAll(list, "\n", "|") + ")$")
	for _, e := range entries {
		if !known.MatchString(e.Name()) {
			t.Errorf("the CLI writes %s, which cli_files in install.sh lacks", e.Name())
		}
	}
}
