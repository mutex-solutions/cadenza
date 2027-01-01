//go:build linux || darwin

package launch

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// What starts has to be sure, or nobody is asked. Four programs that only start
// the command that they are given are followed to it. passers says which options
// may stand before that command, each with a NUL behind it, which no word can
// have: what isn't matched here is refused, whatever it would do. So is a --, and
// a second option of nice: BusyBox's nice and nohup would start a file of that name.
var passers = map[string]*regexp.Regexp{
	"env":     optionsOf(``),
	"nohup":   optionsOf(``),
	"nice":    optionsOf(`(?:-\d+ |(?:-n ?|--adjustment[ =])[+-]?\d+ )?`),
	"timeout": optionsOf(`(?:-[fpv]+ |--(?:foreground|preserve-status|verbose) |(?:-[fpv]*k ?|--kill-after[ =])` + aTime + ` |(?:-[fpv]*s ?|--signal[ =])\w[\w+-]* )*`),
}

const aTime = `\d*\.?\d+[smhd]?`

var isTime = regexp.MustCompile(`^` + aTime + `$`)

func optionsOf(all string) *regexp.Regexp {
	return regexp.MustCompile(strings.ReplaceAll(`^`+all, " ", `\x00`))
}

// throughNone have so many ways to choose what they start that nothing is given
// through them.
var throughNone = regexp.MustCompile(`^(?:ionice|setsid|stdbuf|time|xargs|flock|caffeinate|chrt|taskset|unshare|sudo|doas|` + manyInOne + `)$`)

// manyInOne are files that are many programs. A link to one is the program that
// the link is called: ls, or env. BusyBox and toybox know themselves by the
// beginning of their name: busybox.static, toybox-x86_64.
const manyInOne = `busybox.*|toybox.*|coreutils`

var isManyInOne = regexp.MustCompile(`^g?(?:` + manyInOne + `)$`)

// mostPassers is how many of them may stand in a row.
const mostPassers = 8

// UnsureStartError is a word with which it can't be told what starts, or with
// Through a program that nothing is given through.
type UnsureStartError struct {
	Word    string
	By      string // the interpreter that has this option
	Why     Why
	Through bool
}

// Why says more of such a word, where something else works than for any other.
type Why string

// The reasons there are.
const (
	SetsLoaded  Why = "variable" // env would set one that decides what is loaded
	NamedLike   Why = "named"    // a file is there, but the interpreter may have a command of that name
	FromFolder  Why = "module"   // python would look for a module in the folder too
	CodeImports Why = "imports"  // and for those that its code needs
	NotGiven    Why = "refused"  // it is one that nothing is given to
	BySystem    Why = "system"   // it is a file in which the system shows itself
	OddPath     Why = "path"     // node may read the path of the script as another one

	BehindCode Why = "behind" // the interpreter may do something else for a word behind the code
)

func (e *UnsureStartError) Error() string { return "unclear what starts with " + e.Word }

// interpreters run the file that they are given, whatever its first line says:
// only perl may start another one that is named there.
var interpreters = regexp.MustCompile(`^(?:sh|bash|dash|ash|zsh|ksh|mksh|pythonw?|pypy|perl|ruby|node|nodejs|php)[-0-9.]*$`)

// refused are the interpreters that nothing is given to, by the beginning of a name
// in small letters. Each may run another file than the one that it is given: bun one
// whose name differs in upper and lower case, deno one that deno.json names, pwsh one
// behind a backslash, Rscript .Rprofile of the folder. The others are rare enough
// that nobody has to know what they do. bun is bunx, which starts a package, by any
// name that ends so.
var (
	refused = regexp.MustCompile(`^(bunx?|deno|rscript|csh|tcsh|fish|nu|pwsh|osascript|lua|luajit|tclsh)(?:[-.\d].*)?$`)
	isBunx  = regexp.MustCompile(`bunx(?:[-.]*\d.*|[-.]*|\.exe)$`)
)

// notGiven refuses such a program: by the word that calls it, by its own name and
// by that of each link that leads from there to the file. Where they don't lead to
// one it is refused, too.
func notGiven(program, word string) error {
	names, whole := linkNames(program)
	for _, name := range append(names, filepath.Base(word)) {
		small := strings.ToLower(name)
		if m := refused.FindStringSubmatch(small); m != nil {
			known := name[:len(m[1])]
			return &UnsureStartError{Word: known, By: known, Why: NotGiven}
		}
		if isBunx.MatchString(small) {
			return &UnsureStartError{Word: "bunx", By: "bunx", Why: NotGiven}
		}
	}
	if !whole {
		return &UnsureStartError{Word: filepath.Base(program)}
	}
	if bySystem(program) {
		return &UnsureStartError{Word: program, Why: BySystem}
	}
	return nil
}

// linkNames are the names on the way from a program to its file, the first and the
// last too. whole says that the way ends at a file.
func linkNames(program string) (names []string, whole bool) {
	for range mostLinks + 1 {
		names = append(names, filepath.Base(program))
		info, err := os.Lstat(program)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			return names, err == nil
		}
		to, err := os.Readlink(program)
		if err != nil {
			return names, false
		}
		if !filepath.IsAbs(to) {
			dir, _ := filepath.Split(program)
			to = dir + to
		}
		// Not Join: behind a link to a folder .. is another one.
		dir, name := filepath.Split(to)
		if dir, err = filepath.EvalSymlinks(dir); err != nil {
			return names, false
		}
		program = filepath.Join(dir, name)
	}
	return names, false
}

// mostLinks is how many links the system follows to a file.
const mostLinks = 40

// anyInterpreter is one of them by its name without the version, plain says which
// that is: python of python3.13t, and of pythonw, which only has no window. It only
// decides what is looked at more closely; what a first line may name is in interpreters.
var (
	anyInterpreter = regexp.MustCompile(strings.TrimSuffix(interpreters.String(), "[-0-9.]*$") + "$")
	version        = regexp.MustCompile(`(?:[-.]*(?:\d.*)?|\.exe)$`)
)

func plain(name string) string {
	name = name[:version.FindStringIndex(name)[0]]
	if name == "pythonw" {
		return "python"
	}
	return name
}

// foldNames says that names count without upper and lower case, as they do for
// the files of a Mac.
var foldNames = runtime.GOOS == "darwin"

func called(path string) string {
	if foldNames {
		return strings.ToLower(filepath.Base(path))
	}
	return filepath.Base(path)
}

// kind is the name of a passer or an interpreter that a program goes by, "" if
// it is neither. On a Mac GNU's timeout is called gtimeout, and its others alike.
func kind(program string) string {
	for _, name := range namesOf(program) {
		if short := strings.TrimPrefix(name, "g"); isPasser(short) {
			return short
		}
		if anyInterpreter.MatchString(plain(name)) {
			return name
		}
	}
	return ""
}

func isNode(name string) bool { return strings.HasPrefix(plain(name), "node") }

func isPasser(short string) bool { return passers[short] != nil || throughNone.MatchString(short) }

// calledPasser refuses a passer's name that only a link has: the file it leads to
// may do anything else with the words.
func calledPasser(program string) error {
	for i, name := range namesOf(program) {
		short := strings.TrimPrefix(name, "g")
		if isPasser(short) && i > 0 {
			return &UnsureStartError{Word: short, Through: throughNone.MatchString(short)}
		}
		if isPasser(short) {
			break
		}
	}
	return nil
}

// namesOf are the names a program may go by: first the one of the file that a link
// leads to, for that is what runs, then its own, for some files are many
// programs; of those that are known to be, only its own.
func namesOf(program string) []string {
	own := called(program)
	if whole, err := filepath.EvalSymlinks(program); err == nil && !isManyInOne.MatchString(called(whole)) {
		return []string{called(whole), own}
	}
	return []string{own}
}

// onlyBash reports whether each name that a program goes by is bash's.
func onlyBash(program string) bool {
	return !slices.ContainsFunc(namesOf(program), func(name string) bool { return plain(name) != "bash" })
}

// started remembers what the command really starts: the program, what a program
// that only passes a command on starts for it, and a script that is given to an
// interpreter. Of each it has to be clear what runs.
func (l *looking) started(plan keywire.Request) error {
	program, words := plan.Program, plan.Argv
	if err := calledPasser(program); err != nil {
		return err
	}
	name := kind(program)
	if len(words) > 0 {
		words = words[1:]
	}
	for passed := 0; passers[name] != nil; passed++ {
		if passed == mostPassers {
			return &UnsureStartError{Word: name}
		}
		next, rest, err := l.passedOn(name, words)
		if err != nil || next == "" {
			return err
		}
		word := words[len(words)-len(rest)-1]
		if err := notGiven(next, word); err != nil {
			return err
		}
		if err := calledPasser(next); err != nil {
			return err
		}
		if !l.add(next, l.asFound(word)) {
			return unclear(next)
		}
		if err := l.runner(next, startedBy(next, word)); err != nil {
			return err
		}
		program, name, words = next, kind(next), rest
	}
	if throughNone.MatchString(name) {
		return &UnsureStartError{Word: name, Through: true}
	}
	if name == "" {
		return nil
	}
	l.interprets = true
	return l.script(words, name, program)
}

// startedBy is the path that a passer starts: the word, or what it was found by.
func startedBy(path, word string) string {
	if strings.Contains(word, "/") {
		return word
	}
	return path
}

func (l *looking) asFound(word string) File {
	if strings.Contains(word, "/") {
		return File{Started: true}
	}
	return File{Started: true, Name: word, Search: l.search}
}

// passedOn is the program that a passer of this name starts, and the words after
// it. There is none where the words are over.
func (l *looking) passedOn(name string, words []string) (program string, rest []string, err error) {
	before := passers[name].FindString(strings.Join(words, "\x00") + "\x00")
	words = words[strings.Count(before, "\x00"):]
	if name == "env" {
		if words, err = pastVariables(words); err != nil {
			return "", nil, err
		}
	}
	if name == "timeout" && len(words) > 0 {
		if !isTime.MatchString(words[0]) {
			return "", nil, &UnsureStartError{Word: words[0]}
		}
		words = words[1:]
	}
	if len(words) == 0 {
		return "", nil, nil
	}
	word := words[0]
	path := l.ways(word)[0]
	if !strings.Contains(word, "/") {
		path = lookup(word, l.search, runs)
	}
	if word == "" || word[0] == '-' || name == "env" && strings.Contains(word, "=") || !runs(path) {
		return "", nil, &UnsureStartError{Word: word}
	}
	return path, words[1:], nil
}

// variable is one that env sets, by a plain name: a shell takes one such as
// BASH_FUNC_gh%% for a function. env takes every word with a = for a variable, so
// where this doesn't match one, nothing is asked.
var variable = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// pastVariables are the words behind those that env sets. One that names what is
// loaded may not be among them.
func pastVariables(words []string) ([]string, error) {
	for len(words) > 0 && setsVariable(words[0]) {
		words = words[1:]
	}
	if len(words) > 0 && variable.MatchString(words[0]) {
		return nil, &UnsureStartError{Word: words[0], Why: SetsLoaded}
	}
	return words, nil
}

// setsVariable: one that names what a program loads or starts isn't one, PATH
// above all, for then something else may run.
func setsVariable(word string) bool {
	name, _, _ := strings.Cut(word, "=")
	return variable.MatchString(word) && !keywire.NamesProgram(name)
}

// script is the file that an interpreter is given to run. It has to be there and
// readable, and every word before it has to be known. Its first line counts only
// for perl, which starts what that names.
func (l *looking) script(words []string, interpreter, program string) error {
	at, sure := scriptAt(interpreter, words, onlyBash(program))
	if !sure {
		return l.unsure(interpreter, words, at)
	}
	if at < 0 {
		return nil
	}
	if !l.isFile(words[at]) { // a shell would look for it in the PATH, others have commands of their own there
		return l.unsure(interpreter, words, at)
	}
	if strings.HasPrefix(interpreter, "perl") {
		if err := l.perls(words[at]); err != nil {
			return err
		}
	}
	path := l.ways(words[at])[0]
	if bySystem(path) {
		return &UnsureStartError{Word: words[at], By: interpreter, Why: BySystem}
	}
	if _, _, ok := firstLine(path); !ok || !l.compared(path) || !l.readWhole(path) {
		return unclear(path)
	}
	if isNode(interpreter) && !l.oneFile(path, words[at]) {
		return &UnsureStartError{Word: words[at], By: interpreter, Why: OddPath}
	}
	return nil
}

// unsure says what else would work than the word at that place.
func (l *looking) unsure(interpreter string, words []string, at int) error {
	word, name := words[at], plain(interpreter)+" "
	e := &UnsureStartError{Word: word, By: interpreter}
	switch {
	case slices.ContainsFunc(words[:at], func(before string) bool { return code.MatchString(name + before) }):
		e.Why = BehindCode
	case module.MatchString(name + word):
		e.Why = FromFolder
	case imports.MatchString(name + word):
		e.Why = CodeImports
	case word != "" && word[0] != '-' && word[0] != '+' && l.isFile(word):
		e.Why = NamedLike
	}
	return e
}

func (l *looking) isFile(word string) bool { return word != "" && regular(l.ways(word)[0]) }

func (l *looking) perls(word string) error {
	path := l.ways(word)[0]
	line, another, ok := perlsLine(path)
	if !ok || another && !l.followLine(line) {
		return unclear(path)
	}
	if another && l.namesNode(line) && !l.oneFile(path, word) {
		return &UnsureStartError{Word: word, Why: OddPath}
	}
	return nil
}
