//go:build linux || darwin

package launch

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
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
	`sh|bash|dash|ash|zsh|ksh|mksh|csh|tcsh|fish|nu|pwsh|pythonw?|pypy|perl|ruby|irb|node|nodejs|deno|bun|bunx|php|lua|luajit|java|R|Rscript|tclsh|osascript|env|make|gmake|just|awk|gawk`,
	`git|gh|glab|hub|svn|hg|ssh|scp|sftp|rsync|curl|wget|npm|npx|pnpm|pnpx|yarn|corepack|pip|pipx|uv|uvx|poetry|gem|bundle|composer|cargo|rustc|go|mvn|gradle`,
	`psql|pg_dump|pg_restore|mysql|mysqldump|mariadb|sqlite3|redis-cli|mongosh|aws|az|gcloud|gsutil|kubectl|helm|docker|podman|buildah|skopeo|terraform|tofu|ansible|ansible-playbook|rclone|gpg|openssl`,
}, "|") + `)(?:[-.]*\d.*|[-.]*)$`)

// anyCase is readers without upper and lower case, for the files of a Mac.
var anyCase = regexp.MustCompile(`(?i)` + readers.String())

// readSettings reports whether what the plan starts reads such settings. They
// are remembered then, also those that aren't there.
func (all Files) readSettings() bool {
	return slices.ContainsFunc(all, func(f File) bool { return f.By || f.Started && readsSettings(f.Path) })
}

// settings have room of their own, whatever the guesses before them left. They
// are small: where they aren't, nothing is asked. Nor is it where the hooks can't
// be listed, for git starts them all the same.
func (l *looking) settings() error {
	l.settling = true
	for _, name := range folderSettings {
		l.setting(name, l.folder)
	}
	for _, name := range homeSettings {
		l.setting(name, homeFolder())
	}
	hooks := sumOfHooks(l.folder, l.fits)
	if hooks == ofSystem {
		return &UnsureStartError{Word: gitFolder(l.folder, true) + "/hooks", Why: BySystem}
	}
	if hooks == notListed {
		return &UnclearError{Script: gitFolder(l.folder, true) + "/hooks", Shut: true}
	}
	l.files = append(l.files, File{Name: gitHooks, Above: l.folder, Sum: hooks})
	return nil
}

func (l *looking) setting(name, above string) {
	path := settingsAt(name, above)
	if path != "" && bySystem(path) {
		l.hidden = cmp.Or(l.hidden, path)
	}
	if path == "" || !l.add(path, File{Name: name, Above: above}) {
		l.files = append(l.files, File{Name: name, Above: above, Gone: true})
	}
}

func readsSettings(path string) bool {
	reads := func(path string) bool {
		name := filepath.Base(path)
		return readers.MatchString(name) || foldNames && anyCase.MatchString(name)
	}
	whole, err := filepath.EvalSymlinks(path)
	return reads(path) || err == nil && reads(whole)
}

// folderSettings are such files in a folder, or in the nearest one above it that
// has them, and homeSettings those in the home. They are remembered as the
// program is. The list is of the best known, and never whole.
var (
	folderSettings = []string{
		gitFile, ".git/commondir", ".git/config", ".git/config.worktree", ".hg/hgrc", ".npmrc", "package.json", ".yarnrc", ".yarnrc.yml",
		"GNUmakefile", "makefile", "Makefile", "justfile", "bunfig.toml", "deno.json", "deno.jsonc",
	}
	homeSettings = []string{
		".gitconfig", ".config/git/config", ".hgrc", ".npmrc", ".yarnrc", ".yarnrc.yml", ".curlrc", ".wgetrc", ".psqlrc", ".ssh/config", ".subversion/config",
	}
)

const (
	gitFile  = ".git"
	gitHooks = ".git/hooks"
)

// settingsAt is where the settings of this name are for folder, "" if there are
// none.
func settingsAt(name, folder string) string {
	inGit, is := strings.CutPrefix(name, gitFile+"/")
	if !is {
		return nearest(name, folder)
	}
	path := gitFolder(folder, inGit != "commondir" && inGit != "config.worktree")
	if path == "" || !regular(path+"/"+inGit) {
		return ""
	}
	return path + "/" + inGit
}

// gitFolder is where git keeps what belongs to folder, or what all its
// worktrees have in common. In a worktree or a submodule .git is only a file,
// which says where the rest is.
func gitFolder(folder string, common bool) string {
	path := above(gitFile, folder, func(path string) bool {
		return regular(path) || regular(path+"/HEAD") || regular(path+"/config") || regular(path+"/commondir")
	})
	if regular(path) {
		path = leadsTo(path, "gitdir: ")
	}
	if path != "" && common {
		if other := leadsTo(path+"/commondir", ""); other != "" {
			return other
		}
	}
	return path
}

// tooMany stands for the sum of hooks that don't fit, notListed for that of
// hooks that can't be listed, ofSystem where one is a file of the system's.
const tooMany, notListed, ofSystem = "too many", "not listed", "the system's"

// sumOfHooks is of the names and contents of what git starts by itself, "" if
// there is nothing.
func sumOfHooks(folder string, fits func(os.FileInfo) bool) string {
	git := gitFolder(folder, true)
	if git == "" {
		return ""
	}
	if !nothingAt(git+"/hooks") && bySystem(git+"/hooks") {
		return ofSystem
	}
	entries, err := os.ReadDir(git + "/hooks")
	if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
		return notListed
	}
	if len(entries) == 0 {
		return ""
	}
	h := sha256.New()
	for _, e := range entries {
		if bySystem(git + "/hooks/" + e.Name()) {
			return ofSystem
		}
		info, err := os.Stat(git + "/hooks/" + e.Name())
		if err != nil {
			continue
		}
		contents := ""
		if info.Mode().IsRegular() {
			if !fits(info) {
				return tooMany
			}
			sum, ok := sumOf(git+"/hooks/"+e.Name(), info)
			if !ok {
				return notListed
			}
			contents = sum
		}
		if contents == "" {
			contents = fmt.Sprint(stampOf(info))
		}
		fmt.Fprintf(h, "%q %v %s\n", e.Name(), info.Mode(), contents)
	}
	return hex.EncodeToString(h.Sum(nil))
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
// there is none.
func nearest(name, folder string) string {
	// One of the system's counts as there: it is none that was looked at.
	return above(name, folder, func(path string) bool {
		_, err := os.Lstat(path)
		return err == nil && (regular(path) || bySystem(path))
	})
}

// above is the nearest path of that name that is one. Programs look for it above
// the folder that a link leads to.
func above(name, folder string, is func(string) bool) string {
	folder, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return ""
	}
	for dir := folder; ; dir = filepath.Dir(dir) {
		if path := filepath.Join(dir, name); is(path) {
			return path
		}
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}
