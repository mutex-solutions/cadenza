//go:build linux || darwin

package launch

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// What a command really starts is judged strictly: see started. The files that
// its words name are compared as a help against a swap after the question. Which
// others it opens only the program knows, so no list of ways is whole: the card
// says that the agent can change them.

// endings are what an interpreter puts behind a name that it is given.
var endings = []string{
	".js", ".cjs", ".mjs", ".json", ".node", ".ts", ".cts", ".mts", ".jsx", ".tsx", ".wasm",
	".py", ".pyc", ".rb", ".pl", ".pm", ".sh", ".lua", ".php", ".class", ".jar",
}

// firstFiles are what it opens in a folder that it is given.
var firstFiles = []string{"/index.js", "/index.cjs", "/index.mjs", "/index.json", "/index.ts", "/package.json", "/__main__.py"}

// mostCompleted is for how many arguments such files are looked for.
const mostCompleted = 32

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

// wordsOf are those of a shell's line, without their quotes, and the parts of a
// list. Nothing else of a shell is followed.
func wordsOf(line string) []string {
	var all []string
	var word []byte
	quote := byte(0)
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0 && c == quote:
			quote = 0
		case quote == 0 && (c == '"' || c == '\''):
			quote = c
		case quote != '\'' && c == '\\' && i+1 < len(line):
			i++
			word = append(word, line[i])
		case quote == 0 && strings.IndexByte(" \t\n;`()<>|&!", c) >= 0:
			all, word = append(all, string(word)), nil
		default:
			word = append(word, c)
		}
	}
	all = append(all, string(word))
	for _, one := range all {
		if parts := strings.FieldsFunc(one, func(r rune) bool { return strings.ContainsRune("=@:,;", r) }); len(parts) > 1 {
			all = append(all, parts...)
		}
	}
	return slices.DeleteFunc(all, func(word string) bool { return word == "" })
}

func (l *looking) arguments(args []string) error {
	// What is given as it stands comes first: a guess takes nothing from its room.
	for _, arg := range args {
		for _, name := range spelled(arg) {
			if !l.names(name) {
				return ErrTooLarge
			}
		}
	}
	l.guessing = true
	for i, arg := range args {
		if i == mostCompleted {
			break
		}
		for _, name := range spelled(arg) {
			l.completed(name)
		}
	}
	reads := l.files.readSettings()
	seen := map[string]bool{}
	for _, arg := range args {
		for _, word := range append(wordsOf(arg), arg) {
			if seen[word] {
				continue
			}
			seen[word] = true
			reads = reads || l.namesReader(word)
			l.names(word)
			if l.beside != "" && !strings.Contains(word, "/") {
				l.compared(l.beside + "/" + word)
			}
		}
	}
	if reads || l.files.readSettings() {
		return l.settings()
	}
	return nil
}

// names remembers the files that a name may mean. It is false for one that is
// too large.
func (l *looking) names(name string) bool {
	for _, path := range l.ways(name) {
		if l.compared(path) && runs(path) {
			l.follow(path) // what runs it is remembered too, where it can be told
		}
		if l.tooLarge {
			return false
		}
	}
	return true
}

// completed remembers what an interpreter may open for a name instead.
func (l *looking) completed(name string) {
	for _, path := range l.ways(name) {
		if regular(path) {
			continue
		}
		for _, more := range slices.Concat(endings, firstFiles) {
			if regular(path + more) {
				l.compared(path + more)
			}
		}
	}
}

// ownStreams are other files for each process.
var ownStreams = regexp.MustCompile(`^/(?:dev/(?:std(?:in|out|err)$|fd/)|proc/(?:self|thread-self)/|proc/[^/]+/fd/)`)

// throughItself reports whether a link on the way leads to what is another file for
// each process, such as /proc/self/cwd/x: looked at from here it is not the one that
// the program gets.
func throughItself(path string) bool {
	at, rest := "/", strings.Split(path, "/")
	for links := 0; len(rest) > 0; {
		name := rest[0]
		rest = rest[1:]
		if name == ".." {
			at = filepath.Dir(at)
			continue
		}
		next := filepath.Join(at, name)
		to, err := os.Readlink(next)
		if err != nil {
			at = next
			continue
		}
		if links++; links > mostLinks || ownStreams.MatchString(next+"/") {
			return true
		}
		if filepath.IsAbs(to) {
			at = "/"
		}
		rest = append(strings.Split(to, "/"), rest...)
	}
	return false
}

// compared remembers the file at path by its contents, or that there is none.
// It is true if there is one.
func (l *looking) compared(path string) bool {
	if ownStreams.MatchString(filepath.Clean(path)) || throughItself(path) {
		return false
	}
	if regular(path) && l.add(path, File{Started: runs(path)}) {
		return true
	}
	if !l.tooLarge && !l.knows(path) {
		l.files = append(l.files, File{Path: path, Gone: true, Nothing: nothingAt(path)})
	}
	return false
}

// look is a look at what lies at a path. Tests count them.
var look = os.Stat

// ways are the paths a program may open for a name. The first is the one as it
// is given: it isn't cleaned, for the system follows a link before the ".."
// behind it. A program that tidies the path itself takes a ".." away with the
// name before it, link or not, and a "/" at the end; it starts from the folder
// as it is written or as the system calls it. Where that makes other paths, the
// files there are remembered too. The home is the one that the program gets.
func (l *looking) ways(name string) []string {
	for _, home := range []string{"~/", "$HOME/", "${HOME}/"} {
		if rest, ok := strings.CutPrefix(name, home); ok {
			return []string{l.folder + "/" + name, homeFolder() + "/" + rest, filepath.Join(homeFolder(), rest)}
		}
	}
	var ways []string
	for _, here := range []string{"$PWD/", "${PWD}/"} {
		if rest, ok := strings.CutPrefix(name, here); ok {
			ways = append(ways, l.folder+"/"+name) // only a shell's line puts the folder in
			name = rest
		}
	}
	if filepath.IsAbs(name) {
		return slices.Compact(append(ways, name, filepath.Clean(name)))
	}
	ways = append(ways, l.folder+"/"+name, filepath.Join(l.folder, name), filepath.Join(l.whole(), name))
	return slices.Compact(ways)
}

// whole is the folder as the system calls it.
func (l *looking) whole() string {
	if l.resolved == "" {
		l.resolved = l.folder
		if resolved, err := filepath.EvalSymlinks(l.folder); err == nil {
			l.resolved = resolved
		}
	}
	return l.resolved
}

// oneFile reports whether the path of a script is the same file for node as for the
// system, and remembers where its links lead. node reads a path as an address, also
// the one that a link leads to: it takes a ".." away with a link before it, and
// blanks and control characters from the end, and has only UTF-8.
// word is the path as node gets it.
func (l *looking) oneFile(path, word string) bool {
	tidy := filepath.Clean(word)
	if !filepath.IsAbs(word) {
		tidy = filepath.Join(l.whole(), word)
	}
	whole, err := filepath.EvalSymlinks(path)
	if err != nil || oddPath(path) || oddPath(tidy) || oddPath(whole) {
		return false
	}
	// Not only the same file: it may have two names, and a link to each. Some versions
	// of node tidy only the word, and follow what is written in a link as the system does.
	if other, err := filepath.EvalSymlinks(tidy); err != nil || other != whole || asNode(tidy) != whole || !l.compared(path) || !l.compared(tidy) {
		return false
	}
	for i, f := range l.files {
		if !f.Gone && (f.Path == path || f.Path == tidy) {
			l.files[i].Whole, l.files[i].Tidied = whole, f.Path == tidy
		}
	}
	return true
}

// asNode is where a tidied path leads for node, "" if that doesn't end. It tidies what
// is written in a link too, before it follows the next one, and has only UTF-8.
func asNode(path string) string {
	for range mostLinks + 1 {
		next := pastLink(path)
		if next == path {
			return path
		}
		if !utf8.ValidString(next) {
			return ""
		}
		path = next
	}
	return ""
}

// pastLink puts what is written in the first link of a path in its place.
func pastLink(path string) string {
	for i := 1; i <= len(path); i++ {
		if i < len(path) && path[i] != '/' {
			continue
		}
		to, err := os.Readlink(path[:i])
		if err != nil {
			continue
		}
		if !filepath.IsAbs(to) {
			to = filepath.Dir(path[:i]) + "/" + to
		}
		return filepath.Clean(to + path[i:])
	}
	return path
}

func oddPath(path string) bool {
	return path == "" || path[len(path)-1] <= ' ' || !utf8.ValidString(path)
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
