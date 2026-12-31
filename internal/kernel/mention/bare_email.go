package mention

import (
	"regexp"
	"strings"
)

var (
	mailDomain = regexp.MustCompile("^" + mailLabel + `(?:\.` + mailLabel + ")*")
	// wwwAddress is how a web address without https:// begins on the page.
	wwwAddress = regexp.MustCompile(`^www\.[-a-zA-Z0-9@:%._+~#=]{1,256}\.[a-z]`)
	// taskBox is the box of a task, when the text is a list item.
	taskBox = regexp.MustCompile(`^\[[ \txX]\][ \t]*`)
)

// startsMail are the letters after which the page looks for an email, besides
// the start of a text: a tab inside a line isn't one.
const startsMail = " \n*~("

// ticksInMail is the length of the email that begins here when it has a
// backtick before its @, as in x`@example.org, and otherwise 0. The page takes
// such a backtick for a letter, so it begins no code. Within brackets, which
// may become a link, the page makes no email.
func (s *inline) ticksInMail() int {
	if s.i != s.mailStart || len(s.brackets) > 0 && !s.maybeOpen || !isAlnum(s.text[s.i]) {
		return 0
	}
	end, ticks := mailEnd(s.text[s.i:])
	switch {
	case !ticks:
		s.mailStart = max(s.mailStart, s.i+end) // the next one can begin right behind it
		return 0
	case s.maybeOpen:
		// A bracket in a web address may not open or close a link.
		s.work = -1
		return 0
	}
	return end
}

// mailEnd is the length of the email that s begins with, or 0, and whether a
// backtick stands before its @.
func mailEnd(s string) (end int, ticks bool) {
	if wwwAddress.MatchString(s) {
		return 0, false // the page looks for a web address first: see bareAddress
	}
	at := strings.IndexByte(s[:min(len(s), 65)], '@')
	if at < 0 || !onlyWith(s[:at], mailMarks) {
		return 0, false
	}
	host := s[at+1:]
	n := len(mailDomain.FindString(host[:min(len(host), 256)]))
	if n > 255 || !strings.Contains(host[:n], ".") || n < len(host) && (host[n] == '-' || host[n] == '_') {
		return 0, false
	}
	return at + 1 + n, strings.Contains(s[:at], "`")
}
