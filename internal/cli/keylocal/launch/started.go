//go:build linux || darwin

package launch

import (
	"path/filepath"
	"regexp"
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
	Through bool
}

func (e *UnsureStartError) Error() string { return "unclear what starts with " + e.Word }

// interpreters run the file that they are given, whatever its first line says:
// only perl may start another one that is named there.
var interpreters = regexp.MustCompile(`^(?:sh|bash|dash|ash|zsh|ksh|mksh|csh|tcsh|fish|nu|pwsh|python|pypy|perl|ruby|node|nodejs|deno|bun|php|lua|luajit|Rscript|tclsh|osascript)[-0-9.]*$`)

// kind is the name of a passer or an interpreter that a program goes by, "" if
// it is neither. On a Mac GNU's timeout is called gtimeout, and its others alike.
func kind(program string) string {
	for _, name := range namesOf(program) {
		if short := strings.TrimPrefix(name, "g"); passers[short] != nil || throughNone.MatchString(short) {
			return short
		}
		if interpreters.MatchString(name) {
			return name
		}
	}
	return ""
}

// namesOf are the names a program may go by: first the one of the file that a link
// leads to, for that is what runs, then its own, for some files are many
// programs; of those that are known to be, only its own.
func namesOf(program string) []string {
	own := filepath.Base(program)
	if whole, err := filepath.EvalSymlinks(program); err == nil && !isManyInOne.MatchString(filepath.Base(whole)) {
		return []string{filepath.Base(whole), own}
	}
	return []string{own}
}

// started remembers what the command really starts: the program, what a program
// that only passes a command on starts for it, and a script that is given to an
// interpreter. Of each it has to be clear what runs.
func (l *looking) started(plan keywire.Request) error {
	name, words := kind(plan.Program), plan.Argv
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
		if !l.add(next, l.asFound(words[len(words)-len(rest)-1])) || !l.follow(next) {
			return unclear(next)
		}
		name, words = kind(next), rest
	}
	if throughNone.MatchString(name) {
		return &UnsureStartError{Word: name, Through: true}
	}
	if name == "" {
		return nil
	}
	return l.script(words, name)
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
	for name == "env" && len(words) > 0 && setsVariable(words[0]) {
		words = words[1:]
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
	if word == "" || word[0] == '-' || name == "env" && strings.Contains(word, "=") || !runs(path) || ownStreams.MatchString(filepath.Clean(path)) {
		return "", nil, &UnsureStartError{Word: word}
	}
	return path, words[1:], nil
}

// variable is one that env sets, by a plain name: a shell takes one such as
// BASH_FUNC_gh%% for a function. env takes every word with a = for a variable, so
// where this doesn't match one, nothing is asked.
var variable = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// setsVariable: one that names what a program loads or starts isn't one, PATH
// above all, for then something else may run.
func setsVariable(word string) bool {
	name, _, _ := strings.Cut(word, "=")
	return variable.MatchString(word) && !keywire.NamesProgram(name)
}

// script is the file that an interpreter is given to run. It has to be there and
// readable, and every word before it has to be known. Its first line counts only
// for perl, which starts what that names.
func (l *looking) script(words []string, interpreter string) error {
	at, sure := scriptAt(interpreter, words)
	if !sure {
		return &UnsureStartError{Word: words[at], By: interpreter}
	}
	if at < 0 {
		return nil
	}
	if !l.isFile(words[at]) { // a shell would look for it in the PATH, others have commands of their own there
		return &UnsureStartError{Word: words[at], By: interpreter}
	}
	if strings.HasPrefix(interpreter, "perl") {
		if err := l.perls(words[at]); err != nil {
			return err
		}
	}
	path := l.ways(words[at])[0]
	if _, _, ok := firstLine(path); !ok || !l.compared(path) {
		return unclear(path)
	}
	return nil
}

func (l *looking) isFile(word string) bool { return word != "" && regular(l.ways(word)[0]) }

func (l *looking) perls(word string) error {
	path := l.ways(word)[0]
	if line, another, ok := perlsLine(path); !ok || another && !l.followLine(line) {
		return unclear(path)
	}
	return nil
}
