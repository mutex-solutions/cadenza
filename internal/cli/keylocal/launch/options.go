//go:build linux || darwin

package launch

import (
	"regexp"
	"strings"
)

// code are the words with which the command itself stands in the words behind
// them, by the interpreter's name without its version: nothing is looked for then.
// Those of python only with I: without it the folder or the home may have a module
// that python loads, before the code too.
var code = regexp.MustCompile(`^(?:` +
	`(?:sh|bash|dash|ash|zsh|ksh|mksh) -[euxl]*c|` +
	`(?:python|pypy) -[uEBOsP]*I[uEIBOsP]*[cm]|(?:perl|ruby) -[wlnap]*e|(?:node|nodejs) (?:-e|-p|-pe|--eval|--print)|` +
	`php -r|` +
	`(?:bash|python|perl|ruby|node|nodejs|php) --(?:version|help))$`)

// module and imports are the words, for a module and for code, with which python
// looks for modules in the folder too, by the interpreter's name.
var (
	module  = regexp.MustCompile(`^(?:python|pypy) -[A-VY-Zabd-ln-z]*m`)
	imports = regexp.MustCompile(`^(?:python|pypy) -[A-VY-Zabd-ln-z]*c`)
)

// commands is node with a word of its own in the place of a script, such as run:
// there only a word with a dot or a slash is taken for one.
var commands = regexp.MustCompile(`^(?:node|nodejs) [^./]+$`)

// shellOption is an option of a shell that takes the next word, if that is one of
// shellSettings.
var (
	shellOption   = regexp.MustCompile(`^(?:sh|bash|dash|ash|zsh|ksh|mksh) -[eux]*o$|^bash -[Eeux]*o$`)
	shellSettings = regexp.MustCompile(`^(?:pipefail|errexit|nounset|xtrace)$`)
)

// scriptAt is which of an interpreter's words is the script that it runs, -1 if
// none is. Before it only a few harmless options are known, those that a first
// line may carry. With any other word there it isn't sure, and at is that one:
// each interpreter reads its options in a way of its own, and one that is read
// wrongly would make another file the script. trap says that the interpreter is
// bash by each of its names: only then may it have -E.
func scriptAt(interpreter string, words []string, trap bool) (at int, sure bool) {
	name := plain(interpreter) + " "
	for at = 0; at < len(words); at++ {
		word := words[at]
		switch {
		case word == "":
			return at, false
		case !trap && word[0] == '-' && name == "bash " && strings.Contains(word, "E"):
			return at, false
		case word[0] != '-' && word[0] != '+':
			return at, !commands.MatchString(name + word)
		case code.MatchString(name + word):
			return behindCode(name, words, at)
		case harmless.MatchString(name + word):
		case shellOption.MatchString(name+word) && at+1 < len(words) && shellSettings.MatchString(words[at+1]):
			at++
		default:
			return at, false
		}
	}
	return -1, true
}

// takesWords are the shells that take what follows their code as the code's own
// words, but for an option among the first two.
var takesWords = regexp.MustCompile(`^(?:sh|bash|dash|ash|zsh|ksh|mksh) $`)

// behindCode looks at what follows such a word. Only python takes all of it for
// the program's own. Any other interpreter may read an option there, a command of
// its own as node does, or a word with a | that it starts as perl does: so nothing
// may follow the code, but for takesWords. Nothing may follow --version or --help
// either.
func behindCode(name string, words []string, at int) (int, bool) {
	last := at + 1 // the code
	switch {
	case words[at] == "--version" || words[at] == "--help":
		last = at
	case last == len(words): // there is none: it would be read from elsewhere
		return at, false
	case name == "python " || name == "pypy ":
		return -1, true
	case takesWords.MatchString(name):
		last = len(words)
	}
	for i := at + 1; i < len(words) && i < at+3; i++ {
		option := strings.HasPrefix(words[i], "-") || strings.HasPrefix(words[i], "+")
		if i > last || option && (i == at+1 || words[i] != "--") {
			return i, false
		}
	}
	return -1, true
}
