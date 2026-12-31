//go:build linux || darwin

package launch

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// passers start the command that they are given, and do no more than that.
var passers = regexp.MustCompile(`^(?:env|nice|ionice|nohup|timeout|gtimeout|setsid|stdbuf|time|xargs|flock|sudo|doas|caffeinate|chrt|taskset|unshare)$`)

// unclear says of a word before that command that with it nobody can tell which
// program starts, or in which folder. It isn't read any further, but refused.
var unclear = map[string]func(word string) bool{
	"env":     func(word string) bool { return word[0] == '-' && word != "--" || strings.HasPrefix(word, "PATH=") },
	"unshare": regexp.MustCompile(`^(?:-[^-]*[wR]|--(?:w|ro))`).MatchString,
	"sudo":    withPrivileges,
	"doas":    withPrivileges,
}

// withPrivileges takes only the options that change neither, with a value in the
// same word: another word could be the program.
func withPrivileges(word string) bool {
	return word[0] == '-' && !plainOption.MatchString(word) || strings.HasPrefix(word, "PATH=")
}

var plainOption = regexp.MustCompile(`^(?:--|-[nEH]+|-u[A-Za-z0-9_.-]+|--(?:user=.+|non-interactive|preserve-env.*|set-home))$`)

// UnsureStartError is a word with which it can't be told what starts.
type UnsureStartError struct{ Word string }

func (e *UnsureStartError) Error() string { return "unclear what starts with " + e.Word }

// interpreters run the file that they are given, whatever its first line says.
var interpreters = regexp.MustCompile(`^(?:sh|bash|dash|ash|zsh|ksh|mksh|csh|tcsh|fish|nu|pwsh|python|pypy|perl|ruby|node|nodejs|deno|bun|php|lua|luajit|Rscript|tclsh|osascript)[-0-9.]*$`)

// started remembers what the command really starts: the program, what a program
// that only passes a command on starts for it, and a script that is given to an
// interpreter. Of each it has to be clear what runs.
func (l *looking) started(plan keywire.Request) error {
	program, words := plan.Program, plan.Argv
	if len(words) > 0 {
		words = words[1:]
	}
	for passed := 0; passed < 8 && passers.MatchString(filepath.Base(program)); passed++ {
		next, rest, err := l.passedOn(words, unclear[filepath.Base(program)])
		if err != nil {
			return err
		}
		if next == "" {
			return nil
		}
		if !l.add(next, l.asFound(words[len(words)-len(rest)-1])) || !l.follow(next) {
			return &UnclearError{next}
		}
		program, words = next, rest
	}
	if interpreters.MatchString(filepath.Base(program)) {
		return l.script(words, noScript(filepath.Base(program)))
	}
	return nil
}

func (l *looking) asFound(word string) File {
	if strings.Contains(word, "/") {
		return File{Started: true}
	}
	return File{Started: true, Name: word, Search: l.search}
}

// passedOn is the first of the words that is a program, and the words after it.
func (l *looking) passedOn(words []string, unclear func(string) bool) (program string, rest []string, err error) {
	for i, word := range words {
		if unclear != nil && word != "" && unclear(word) {
			return "", nil, &UnsureStartError{word}
		}
		if word == "" || word[0] == '-' || strings.Contains(word, "=") {
			continue
		}
		path := l.ways(word)[0]
		if !strings.Contains(word, "/") {
			path = lookup(word, l.search, runs)
		}
		if path != "" && runs(path) {
			return path, words[i+1:], nil
		}
	}
	return "", nil, nil
}

// noScript is the option after which what runs stands in the words themselves.
func noScript(interpreter string) *regexp.Regexp {
	switch strings.TrimRight(interpreter, "-0123456789.") {
	case "sh", "bash", "dash", "ash", "zsh", "ksh", "mksh", "csh", "tcsh", "fish", "nu", "pwsh":
		return regexp.MustCompile(`^-[A-Za-z]*c`)
	case "python", "pypy":
		return regexp.MustCompile(`^-[A-Za-z]*[cm]`)
	}
	return regexp.MustCompile(`^(?:-[A-Za-z]*[eEpr]|--(?:eval|print|run)\b)`)
}

// script is the first of the words that is a file. It has to be readable, but
// its first line counts for nothing here.
func (l *looking) script(words []string, noScript *regexp.Regexp) error {
	for _, word := range words {
		if word == "" || word[0] == '-' {
			if noScript.MatchString(word) {
				return nil
			}
			continue
		}
		if path := l.ways(word)[0]; regular(path) {
			if _, _, ok := firstLine(path); !ok || !l.compared(path) {
				return &UnclearError{path}
			}
			return nil
		}
	}
	return nil
}
