//go:build linux || darwin

package launch

import (
	"regexp"
	"strings"
)

// code are the words with which the command itself stands in the words behind
// them, by the interpreter's name without its version: nothing is looked for then.
// A module of python only with I: without it the folder or the home may have it.
var code = regexp.MustCompile(`^(?:` +
	`(?:sh|bash|dash|ash|zsh|ksh|mksh) -[euxl]*c|(?:csh|tcsh|fish|nu|pwsh) -c|` +
	`(?:python|pypy) -[uEIBOsP]*c|(?:python|pypy) -[uEBOsP]*I[uEIBOsP]*m|(?:perl|ruby) -[wlnap]*e|(?:node|nodejs) (?:-e|-p|-pe|--eval|--print)|` +
	`php -r|(?:Rscript|osascript) -e|` +
	`(?:bash|python|perl|ruby|node|nodejs|php|deno|bun) --(?:version|help))$`)

// commands are interpreters with words of their own in the place of a script, such
// as run: there only a word with a dot or a slash is taken for one.
var commands = regexp.MustCompile(`^(?:node|nodejs|deno|bun) [^./]+$`)

// shellOption is an option of a shell that takes the next word, if that is one of
// shellSettings.
var (
	shellOption   = regexp.MustCompile(`^(?:sh|bash|dash|ash|zsh|ksh|mksh) -[eux]*o$`)
	shellSettings = regexp.MustCompile(`^(?:pipefail|errexit|nounset|xtrace)$`)
)

// scriptAt is which of an interpreter's words is the script that it runs, -1 if
// none is. Before it only a few harmless options are known, those that a first
// line may carry. With any other word there it isn't sure, and at is that one:
// each interpreter reads its options in a way of its own, and one that is read
// wrongly would make another file the script.
func scriptAt(interpreter string, words []string) (at int, sure bool) {
	name := strings.TrimRight(interpreter, "-0123456789.") + " "
	for at = 0; at < len(words); at++ {
		word := words[at]
		switch {
		case word == "":
			return at, false
		case word[0] != '-' && word[0] != '+':
			return at, !commands.MatchString(name + word)
		case code.MatchString(name + word):
			return -1, true
		case harmless.MatchString(name + word):
		case shellOption.MatchString(name+word) && at+1 < len(words) && shellSettings.MatchString(words[at+1]):
			at++
		default:
			return at, false
		}
	}
	return -1, true
}
