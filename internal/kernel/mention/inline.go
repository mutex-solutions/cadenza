package mention

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// inline reads the text of one block from the left, as CommonMark's second
// phase does, and steps over what isn't running text.
type inline struct {
	text string
	defs labels
	// table: the text can be a table, so a name can follow a |.
	table bool
	i     int
	// work is what may still be spent on looking ahead for the end of links
	// and tags, so that no text takes long. A block that needs more has no names.
	work       int
	addressEnd int // already checked for backticks up to here
	mailStart  int // where the page may begin an email, when i is there

	found    []Mention
	brackets []bracket
	// maybeOpen: a bracket stands in a web address, so it may be none.
	maybeOpen bool
	// noLinkEnd is where the last brackets end that look like a link and are none.
	noLinkEnd int
	// ticks is where the last run of each number of backticks begins.
	ticks                map[int]int
	italic               underscores
	codeDepth, linkDepth int
}

// underscores are the marks that opened italic or bold text.
type underscores struct {
	open int  // those that still can be closed, at least
	seen bool // whether there was one
}

type bracket struct {
	at    int
	image bool
	// dead: it holds a link, so it can't be one.
	dead bool
}

func scanInline(text string, defs labels, table, firstInItem bool) []Mention {
	// The page takes the space off the start of a text.
	start := skipSpace(text, 0)
	if firstInItem {
		start += len(taskBox.FindString(text[start:]))
	}
	s := inline{text: text, defs: defs, table: table, i: start, mailStart: start, work: 1<<16 + 32*len(text)}
	for s.i < len(text) {
		if s.work < 0 {
			return nil
		}
		s.step()
	}
	if s.work < 0 {
		return nil
	}
	return s.found
}

func (s *inline) step() {
	switch c := s.text[s.i]; {
	case c == '\\' && s.i+1 < len(s.text) && isPunct(s.text[s.i+1]):
		s.i += 2
	case c == '`':
		s.code()
	case c == '<':
		n, ok := angleEnd(s.text[s.i:])
		s.work -= n
		if ok {
			s.tag(s.text[s.i : s.i+n])
		} else {
			if strings.HasPrefix(s.text[s.i:], "<!--") {
				s.work = -1 // a comment that never ends
			}
			n = 1
		}
		s.i += n
		if ok {
			s.mailStart = s.i
		}
	case c == '!' && strings.HasPrefix(s.text[s.i+1:], "["):
		s.openBracket(2)
	case c == '[':
		s.openBracket(1)
	case c == ']':
		s.closeBracket()
	case c == '_':
		s.underscore()
	case c == '@':
		s.name()
	default:
		s.letter(c)
	}
}

// letter steps over one letter or mark, or over the email that begins with it.
func (s *inline) letter(c byte) {
	if n := s.ticksInMail(); n > 0 {
		s.i += n
		s.mailStart = s.i
		return
	}
	s.bareAddress()
	s.i++
	if strings.IndexByte(startsMail, c) >= 0 {
		s.mailStart = s.i
	}
}

// bareAddress gives a block up when an address without brackets has a
// backtick: it can be part of the address or begin code.
func (s *inline) bareAddress() {
	if s.i < s.addressEnd {
		return
	}
	rest := s.text[s.i:]
	if strings.HasPrefix(rest, "://") || strings.HasPrefix(rest, "www.") {
		s.addressEnd = wordEnd(s.text, s.i)
		s.work -= s.addressEnd - s.i
		if strings.Contains(s.text[s.i:s.addressEnd], "`") {
			s.work = -1
		}
	}
}

func (s *inline) name() {
	if s.codeDepth > 0 || s.linkDepth > 0 || s.i < s.noLinkEnd {
		s.i++
		return
	}
	m, ok := nameAt(s.text, s.i, s.italic, s.table)
	if !ok || s.nameContinues(m.End) {
		s.i++
		return
	}
	s.found = append(s.found, m)
	s.i = m.End
}

// A mark or tag can disappear between two parts of the same visible word.
// Don't name just its first part, or join parts to invent a new handle.
// A picture counts as a part: it can be drawn as its words.
func (s *inline) nameContinues(end int) bool {
	rest := strings.TrimLeft(s.text[end:], "_.-")
	if rest == "" || !strings.ContainsAny(rest[:1], "*~<") {
		return strings.HasPrefix(rest, "![")
	}
	for {
		rest = strings.TrimLeft(rest, "*~_.")
		if !strings.HasPrefix(rest, "<") {
			return rest != "" && (isNameByte(rest[0]) || strings.HasPrefix(rest, "![") || !endsWord(rest))
		}
		n, ok := angleEnd(rest)
		s.work -= n
		if !ok || s.work < 0 {
			return false
		}
		if isAddress(rest[1 : n-1]) {
			return true
		}
		rest = rest[n:]
	}
}

// code steps over a code span, or over backticks that begin none.
func (s *inline) code() {
	defer func() { s.mailStart = s.i }()
	if s.ticks == nil {
		s.ticks = map[int]int{}
		for i := 0; i < len(s.text); i++ {
			if n := run(s.text[i:]); n > 0 {
				s.ticks[n] = i
				i += n
			}
		}
	}
	n := run(s.text[s.i:])
	s.i += n
	if s.ticks[n] < s.i {
		return
	}
	for i := s.i; i < len(s.text); i++ {
		if m := run(s.text[i:]); m == n {
			s.i = i + n
			return
		} else if m > 0 {
			i += m
		}
	}
}

// run is how many backticks s begins with.
func run(s string) int {
	n := 0
	for n < len(s) && s[n] == '`' {
		n++
	}
	return n
}

// underscore counts the marks that open italic or bold text and those that
// close it.
func (s *inline) underscore() {
	from := s.i
	for s.i < len(s.text) && s.text[s.i] == '_' {
		s.i++
	}
	s.mailStart = s.i
	before, _ := utf8.DecodeLastRuneInString(s.text[:from])
	after, _ := utf8.DecodeRuneInString(s.text[s.i:])
	opens := s.i < len(s.text) && !unicode.IsSpace(after) && (from == 0 || !unicode.IsLetter(before) && !unicode.IsDigit(before))
	if opens {
		s.italic.open += s.i - from
		s.italic.seen = true
	} else {
		s.italic.open = max(0, s.italic.open-(s.i-from))
	}
}

// openBracket steps over the [ of a link, or the ![ of a picture.
func (s *inline) openBracket(n int) {
	s.brackets = append(s.brackets, bracket{at: s.i, image: n == 2})
	s.maybeOpen = s.maybeOpen || s.i < s.addressEnd
	s.i += n
}

// closeBracket drops the names inside the brackets that end here when they
// are a link or a picture, and steps over its address.
func (s *inline) closeBracket() {
	s.maybeOpen = s.maybeOpen || s.i < s.addressEnd
	s.i++
	if len(s.brackets) == 0 {
		return
	}
	last := len(s.brackets) - 1
	b := s.brackets[last]
	s.brackets = s.brackets[:last]
	if b.dead {
		return
	}
	end, ok := s.linkEnd(b)
	if !ok {
		if end = s.wouldBeLink(b); end > 0 {
			s.dropFrom(b.at)
			s.noLinkEnd = end
		}
		return
	}
	s.i, s.mailStart = end, end
	s.dropFrom(b.at)
	for i := last - 1; !b.image && i >= 0 && !s.brackets[i].dead; i-- {
		s.brackets[i].dead = !s.brackets[i].image
		s.work--
	}
}

// dropFrom takes out the names found behind at.
func (s *inline) dropFrom(at int) {
	for len(s.found) > 0 && s.found[len(s.found)-1].Start > at {
		s.found = s.found[:len(s.found)-1]
	}
}

// maxTarget is how far behind "](" the apps look for the ")" of a link.
const maxTarget = 2048

// wouldBeLink is where "[words][label]" or "[words](address)" ends that is no
// link, as when no address has that label, or 0. The page shows it as typed
// and the apps mark no name in it, so it names nobody.
func (s *inline) wouldBeLink(b bracket) int {
	words := strings.TrimPrefix(s.text[b.at:s.i-1], "!")[1:]
	rest := s.text[s.i:]
	if rest == "" || rest[0] != '[' && rest[0] != '(' {
		return 0
	}
	if s.work -= len(words); strings.ContainsAny(words, "[]\n") {
		return 0
	}
	n := strings.IndexAny(rest, "]\n")
	if rest[0] == '(' {
		n = strings.IndexByte(rest[:min(len(rest), maxTarget+2)], ')')
	}
	if s.work -= max(n, 0); n < 0 || rest[n] == '\n' {
		return 0
	}
	return s.i + n + 1
}

// linkEnd is where the link or picture ends whose words are in b and end at s.i.
func (s *inline) linkEnd(b bracket) (int, bool) {
	rest := s.text[s.i:]
	n, ok := targetEnd(rest)
	s.work -= n
	if ok {
		return s.i + n, true
	}
	if n := labelEnd(rest, maxLabel); n > 2 {
		s.work -= n
		if s.defs.has(rest[1 : n-1]) {
			return s.i + n, true
		}
	}
	words := strings.TrimPrefix(s.text[b.at:s.i-1], "!")[1:]
	if len(s.defs) == 0 || len(words) > maxLabel {
		return 0, false
	}
	if s.work -= len(words); !s.defs.has(words) {
		return 0, false
	}
	if strings.HasPrefix(rest, "[]") {
		return s.i + 2, true
	}
	return s.i, true
}

func isPunct(c byte) bool { return c > ' ' && c < 0x7f && !isAlnum(c) }
