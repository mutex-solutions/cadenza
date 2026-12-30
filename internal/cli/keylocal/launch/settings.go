//go:build linux || darwin

package launch

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

// readers are programs that take settings from the folder they run in or from
// the home, and among those may be other programs to start. Interpreters count
// too: what they run may do the same.
var readers = regexp.MustCompile(`^(?:` + strings.Join([]string{
	`sh|bash|dash|ash|zsh|ksh|mksh|csh|tcsh|fish|nu|pwsh|python|pypy|perl|ruby|irb|node|nodejs|deno|bun|bunx|php|lua|luajit|java|R|Rscript|tclsh|osascript|env|make|gmake|just|awk|gawk`,
	`git|gh|glab|hub|svn|hg|ssh|scp|sftp|rsync|curl|wget|npm|npx|pnpm|pnpx|yarn|corepack|pip|pipx|uv|uvx|poetry|gem|bundle|composer|cargo|rustc|go|mvn|gradle`,
	`psql|pg_dump|pg_restore|mysql|mysqldump|mariadb|sqlite3|redis-cli|mongosh|aws|az|gcloud|gsutil|kubectl|helm|docker|podman|buildah|skopeo|terraform|tofu|ansible|ansible-playbook|rclone|gpg|openssl`,
}, "|") + `)[-0-9.]*$`)

// Settings reports whether what the plan starts reads settings of the folder
// or the home. They are remembered then, also those that aren't there.
func (all Files) Settings() bool {
	return slices.ContainsFunc(all, func(f File) bool { return f.Above != "" })
}

func (all Files) readSettings() bool {
	return slices.ContainsFunc(all, func(f File) bool { return f.By || f.Started && readsSettings(f.Path) })
}

func (l *looking) settings() error {
	for _, name := range settingsNames {
		path := settingsAt(name, l.folder)
		if path == "" {
			l.files = append(l.files, File{Name: name, Above: l.folder, Gone: true})
		} else if !l.add(path, File{Name: name, Above: l.folder}) {
			return &UnclearError{path}
		}
	}
	return nil
}

func readsSettings(path string) bool {
	whole, err := filepath.EvalSymlinks(path)
	return readers.MatchString(filepath.Base(path)) || err == nil && readers.MatchString(filepath.Base(whole))
}

// settingsNames are such files in a folder, or in the nearest one above it that
// has them. They are remembered as the program is. In a worktree or submodule
// of git the folder has only a file .git, which says where the rest is.
const (
	gitFile     = ".git"
	gitCommon   = gitFile + " commondir"
	gitConfig   = gitFile + " config"
	gitWorktree = gitFile + " config.worktree"
	dirCommon   = ".git/commondir" // git follows it in a folder of that name, too
	dirConfig   = dirCommon + " config"
)

var settingsNames = []string{".git/config", ".git/config.worktree", gitFile, gitCommon, gitConfig, gitWorktree, dirCommon, dirConfig, ".npmrc", "package.json"}

// settingsAt is where the settings of this name are for folder, "" if there are
// none.
func settingsAt(name, folder string) string {
	file, of, split := strings.Cut(name, " ")
	path := nearest(file, folder)
	if !split || path == "" {
		return path
	}
	word := "gitdir: "
	if file == dirCommon {
		word = ""
	}
	own := leadsTo(path, word)
	if own == "" {
		return ""
	}
	if of == "config" {
		if common := leadsTo(own+"/commondir", ""); common != "" {
			own = common
		}
	}
	if path = own + "/" + of; !regular(path) {
		return ""
	}
	return path
}

// leadsTo is the folder that a file of git names after a word, "" if it names
// none. It is meant from the folder of that file.
func leadsTo(file, word string) string {
	f, err := os.OpenFile(file, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return ""
	}
	defer f.Close()
	text, err := io.ReadAll(io.LimitReader(f, 8<<10))
	if err != nil {
		return ""
	}
	path, ok := strings.CutPrefix(strings.TrimRight(string(text), "\r\n"), word)
	if !ok || path == "" {
		return ""
	}
	if !filepath.IsAbs(path) {
		path = filepath.Dir(file) + "/" + path
	}
	return path
}

func regular(path string) bool {
	info, err := look(path)
	return err == nil && info.Mode().IsRegular()
}

// nearest is the file called name in folder or the nearest one above it, "" if
// there is none. Programs look for it above the folder that a link leads to.
func nearest(name, folder string) string {
	folder, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return ""
	}
	for dir := folder; ; dir = filepath.Dir(dir) {
		path := filepath.Join(dir, name)
		if regular(path) {
			return path
		}
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}
