//go:build linux || darwin

package launch

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// What a command really starts is judged strictly: see started. Which other files
// it opens for its arguments, only the program knows. So every spelling in which
// an argument can hold a path is looked at, and what lies there is remembered.
// It is only a guess, and never refuses a command by itself.

// endings are what an interpreter puts behind a name that it is given.
var endings = []string{
	".js", ".cjs", ".mjs", ".json", ".node", ".ts", ".cts", ".mts", ".jsx", ".tsx", ".wasm",
	".py", ".pyc", ".rb", ".pl", ".pm", ".sh", ".lua", ".php", ".class", ".jar",
}

// firstFiles are what it opens in a folder that it is given.
var firstFiles = []string{"index.js", "index.cjs", "index.mjs", "index.json", "index.node", "index.ts", "index.tsx", "index.jsx", "package.json", "__main__.py", "__init__.py"}

// longestPath is the longest path that a system takes.
const longestPath = 4096

// separators stand between a path and what else an argument says.
// Those of a shell stand in few paths, the others in some: python@3 has a folder.
const (
	shellSeparators = " \t\n;'\"`()<>|&"
	separators      = shellSeparators + "=@:,{}[]$"
)

// given are the words after the program's name, and what the agent's variables
// say.
func given(plan keywire.Request) []string {
	var all []string
	if len(plan.Argv) > 0 {
		all = slices.Clone(plan.Argv[1:])
	}
	for _, v := range plan.Vars {
		_, value, _ := strings.Cut(v, "=")
		all = append(all, value)
	}
	return all
}

// spelled are the paths that an argument is or names after an option: x,
// --name=x, -nx, @x.
func spelled(arg string) []string {
	all := []string{arg}
	if _, value, ok := strings.Cut(arg, "="); ok {
		all = append(all, value)
	}
	if len(arg) > 2 && arg[0] == '-' && arg[1] != '-' {
		all = append(all, arg[2:])
	}
	for _, one := range all {
		if path, ok := strings.CutPrefix(one, "@"); ok {
			all = append(all, path)
		}
	}
	return slices.DeleteFunc(all, func(path string) bool { return path == "" })
}

// parts are what else in an argument could be a path: words are what stands
// between two separators, options what stands behind each of several short ones,
// and ends go from a separator to the end, for a path may have one in it.
func parts(arg string) (words, options, ends []string) {
	arg = home.Replace(arg)
	words = strings.FieldsFunc(arg, func(r rune) bool { return strings.ContainsRune(shellSeparators, r) })
	isSeparator := func(r rune) bool { return strings.ContainsRune(separators, r) }
	for at := 0; at < len(arg); {
		rest := arg[at:]
		end := strings.IndexFunc(rest, isSeparator)
		if end < 0 {
			words = append(words, rest)
			break
		}
		if end > 0 {
			words, ends = append(words, rest[:end]), append(ends, rest)
		}
		at += end + 1
	}
	if strings.HasPrefix(arg, "-") {
		for at := 1; at < len(arg)-1 && isLetter(arg[at]); at++ {
			options = append(options, arg[at+1:])
		}
	}
	return words, options, ends
}

// home is how a shell's line names the home folder.
var home = strings.NewReplacer("${HOME}/", "~/", "$HOME/", "~/")

func isLetter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' || c >= '0' && c <= '9' }

func (l *looking) arguments(words []string) error {
	// What is given as it stands comes first: a guess takes nothing from its room.
	for _, word := range words {
		for _, name := range spelled(word) {
			for _, path := range l.ways(name) {
				if !l.argument(path) {
					return ErrTooLarge
				}
			}
		}
	}
	l.guessing = true
	reads := l.files.readSettings()
	names := folders{}
	seen := map[string]bool{}
	isNew := func(name string) bool {
		was := seen[name] || len(name) > longestPath
		seen[name] = true
		return !was
	}
	for _, word := range words {
		within, options, ends := parts(word)
		reads = reads || slices.ContainsFunc(within, l.namesReader)
		for _, name := range slices.Concat(spelled(word), within, options) {
			if isNew(name) {
				l.guess(name, names)
			}
		}
		for _, name := range ends {
			if isNew(name) {
				l.whole(name)
			}
		}
	}
	if reads || l.files.readSettings() {
		return l.settings()
	}
	return nil
}

// whole remembers the file of a name that has a separator in it.
func (l *looking) whole(name string) {
	for _, path := range l.ways(name) {
		l.found(path)
	}
}

// argument remembers the file at path, or that there is none. If it can be run
// it may name what runs it, and that is remembered where it can be told. It is
// false for a file that is too large.
func (l *looking) argument(path string) bool {
	if l.found(path) {
		if runs(path) {
			l.follow(path)
		}
	} else if !l.knows(path) && !l.tooLarge {
		l.files = append(l.files, File{Path: path, Gone: true})
	}
	return !l.tooLarge
}

// found remembers the file at path by its contents, if there is one.
func (l *looking) found(path string) bool {
	info, err := look(path)
	return err == nil && info.Mode().IsRegular() && l.add(path, File{Started: runs(path)})
}

// look is a look at what lies at a path. Tests count them.
var look = os.Stat

// guess remembers the file that name leads to, or that there is none, and those
// that an interpreter may open for it instead: with an ending, or the first one
// of a folder. A module of Python has dots for its folders. A program beside
// the one that is started may be meant, too: that folder is searched as well.
func (l *looking) guess(name string, in folders) {
	if l.beside != "" && !strings.Contains(name, "/") {
		l.found(l.beside + "/" + name)
	}
	for _, path := range l.ways(name) {
		if l.argument(path); regular(path) {
			continue
		}
		if len(filepath.Base(path)) > longestName {
			continue
		}
		dir, base := filepath.Split(path)
		all := []string{path}
		if strings.Contains(base, ".") && module.MatchString(base) {
			all = append(all, dir+strings.ReplaceAll(base, ".", "/"))
		}
		for _, path := range all {
			dir, base := filepath.Split(path)
			for _, ending := range endings {
				if in.may(dir, base+ending) {
					l.found(path + ending)
				}
			}
			if in.may(dir, base) || strings.Trim(base, ".") == "" {
				for _, first := range firstFiles {
					if in.may(path+"/", first) {
						l.found(path + "/" + first)
					}
				}
			}
		}
	}
}

var module = regexp.MustCompile(`^[A-Za-z0-9_.]+$`)

// longestName is the longest name of a file that a system takes.
const longestName = 255

// folders are the names in each folder that was looked into, in small letters:
// a Mac doesn't tell them apart. One look at a folder is enough for all endings.
type folders map[string]map[string]bool

func (f folders) may(dir, name string) bool {
	names, known := f[dir]
	if !known {
		names = map[string]bool{}
		if info, err := look(dir); err == nil && info.IsDir() {
			entries, _ := os.ReadDir(dir)
			for _, e := range entries {
				names[strings.ToLower(e.Name())] = true
			}
		}
		f[dir] = names
	}
	return names[strings.ToLower(name)]
}

// ways are the paths a program may open for a name. The first is the one as it
// is given: it isn't cleaned, for the system follows a link before the ".."
// behind it. A program that tidies the path itself takes a ".." away with the
// name before it, link or not, and a "/" at the end; it starts from the folder
// as it is written or as the system calls it. Where that makes other paths, the
// files there are remembered too. The home is the one that the program gets.
func (l *looking) ways(name string) []string {
	if rest, ok := strings.CutPrefix(name, "~/"); ok {
		return []string{l.folder + "/" + name, homeFolder() + "/" + rest}
	}
	if filepath.IsAbs(name) {
		return slices.Compact([]string{name, filepath.Clean(name)})
	}
	ways := []string{l.folder + "/" + name, filepath.Join(l.folder, name)}
	if l.resolved == "" {
		l.resolved = l.folder
		if resolved, err := filepath.EvalSymlinks(l.folder); err == nil {
			l.resolved = resolved
		}
	}
	ways = append(ways, filepath.Join(l.resolved, name))
	return slices.Compact(ways)
}

// namesReader reports whether a word names a program that reads settings, by
// its own name or by the one that a link leads to.
func (l *looking) namesReader(word string) bool {
	if readsSettings(word) {
		return true
	}
	if strings.Contains(word, "/") {
		return !filepath.IsAbs(word) && readsSettings(l.folder+"/"+word)
	}
	path := lookup(word, l.search, runs)
	return path != "" && readsSettings(path)
}
