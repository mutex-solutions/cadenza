//go:build linux || darwin

package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// The folder may be one that somebody named: logout takes only the folders
// that cadenza key made there, and leads through no link.
func TestLogoutTakesOnlyTheFoldersOfKeys(t *testing.T) {
	a, _, _, _ := newHelpApp(t)
	dir := a.ConfigDir
	elsewhere := t.TempDir()
	own := keyHash("server", "account", "computer")
	for _, name := range []string{"agents/reviewer.md", "agents/mine/notes", "agents/" + own + "/identity.key", "sessions/one"} {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700))
		must(t, os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600))
	}
	must(t, os.WriteFile(filepath.Join(elsewhere, "kept"), nil, 0o600))
	link := filepath.Join(dir, "agents", keyHash("a link"))
	must(t, os.Symlink(elsewhere, link))
	must(t, cmdLogout(t.Context(), a, nil))
	for path, stays := range map[string]bool{
		filepath.Join(dir, "agents/reviewer.md"): true, filepath.Join(dir, "agents/mine/notes"): true, filepath.Join(elsewhere, "kept"): true, link: true,
		filepath.Join(dir, "agents", own): false, filepath.Join(dir, "sessions"): false,
	} {
		if _, err := os.Lstat(path); (err == nil) != stays {
			t.Errorf("%s: %v, want there: %t", path, err, stays)
		}
	}
	other := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(other, "agents", own), 0o700))
	must(t, forgetKeys(other))
	if _, err := os.Lstat(filepath.Join(other, "agents")); err == nil {
		t.Error("an empty folder stays")
	}
	must(t, os.WriteFile(filepath.Join(other, "agents"), nil, 0o600))
	must(t, forgetKeys(other))
	// The whole folder may be a link, too.
	linked := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(elsewhere, own), 0o700))
	must(t, os.Symlink(elsewhere, filepath.Join(linked, "agents")))
	must(t, forgetKeys(linked))
	if _, err := os.Lstat(filepath.Join(elsewhere, own)); err != nil {
		t.Errorf("logout went through a link: %v", err)
	}
}
