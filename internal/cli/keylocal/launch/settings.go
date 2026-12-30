//go:build linux || darwin

package launch

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// readers are programs that take settings from the folder they run in or from
// the home, and among those may be other programs to start. Interpreters count
// too: what they run may do the same.
var readers = regexp.MustCompile(`^(?:` + strings.Join([]string{
	`sh|bash|dash|ash|zsh|ksh|mksh|fish|pwsh|python|pypy|perl|ruby|irb|node|nodejs|deno|bun|bunx|php|lua|luajit|java|R|Rscript|tclsh|osascript|env|make|gmake|just|awk|gawk`,
	`git|gh|glab|hub|ssh|scp|sftp|rsync|curl|wget|npm|npx|pnpm|pnpx|yarn|corepack|pip|pipx|uv|uvx|poetry|gem|bundle|composer|cargo|rustc|go|mvn|gradle`,
	`psql|pg_dump|pg_restore|mysql|mysqldump|mariadb|sqlite3|redis-cli|mongosh|aws|az|gcloud|gsutil|kubectl|helm|docker|podman|buildah|skopeo|terraform|tofu|ansible|ansible-playbook|rclone|gpg|openssl`,
}, "|") + `)[-0-9.]*$`)

// Settings reports whether what the plan starts reads settings of the folder
// or the home.
func (all Files) Settings() bool {
	for _, f := range all {
		if f.By || f.Started && readsSettings(f.Path) {
			return true
		}
	}
	return false
}

func readsSettings(path string) bool {
	whole, err := filepath.EvalSymlinks(path)
	return readers.MatchString(filepath.Base(path)) || err == nil && readers.MatchString(filepath.Base(whole))
}

// settingsNames are such files in a folder, or in the nearest one above it that
// has them. They are remembered as the program is.
var settingsNames = []string{".git/config", ".npmrc", "package.json"}

// nearest is the file called name in folder or the nearest one above it, "" if
// there is none.
func nearest(name, folder string) string {
	for dir := filepath.Clean(folder); ; dir = filepath.Dir(dir) {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}
