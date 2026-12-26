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
	work int

	found    []Mention
	brackets []bracket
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

func scanInline(text string, defs labels, table bool) []Mention {
	s := inline{text: text, defs: defs, table: table, work: 1<<16 + 32*len(text)}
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
	case c == '!' && strings.HasPrefix(s.text[s.i+1:], "["):
		s.brackets = append(s.brackets, bracket{at: s.i, image: true})
		s.i += 2
	case c == '[':
		s.brackets = append(s.brackets, bracket{at: s.i})
		s.i++
	case c == ']':
		s.closeBracket()
	case c == '_':
		s.underscore()
	case c == '@':
		s.name()
	default:
		s.bareAddress()
		s.i++
	}
}

// bareAddress gives a block up when an address without brackets has a
// backtick: it can be part of the address or begin code.
func (s *inline) bareAddress() {
	rest := s.text[s.i:]
	if strings.HasPrefix(rest, "://") || strings.HasPrefix(rest, "www.") {
		if strings.Contains(rest[:wordEnd(rest, 0)], "`") {
			s.work = -1
		}
	}
}

func (s *inline) name() {
	if s.codeDepth > 0 || s.linkDepth > 0 {
		s.i++
		return
	}
	m, ok := nameAt(s.text, s.i, s.italic, s.table)
	if !ok {
		s.i++
		return
	}
	s.found = append(s.found, m)
	s.i = m.End
}

// code steps over a code span, or over backticks that begin none.
func (s *inline) code() {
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

// closeBracket drops the names inside the brackets that end here when they
// are a link or a picture, and steps over its address.
func (s *inline) closeBracket() {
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
		return
	}
	s.i = end
	for len(s.found) > 0 && s.found[len(s.found)-1].Start > b.at {
		s.found = s.found[:len(s.found)-1]
	}
	for i := last - 1; !b.image && i >= 0 && !s.brackets[i].dead; i-- {
		s.brackets[i].dead = !s.brackets[i].image
		s.work--
	}
}

// linkEnd is where the link or picture ends whose words are in b and end at s.i.
func (s *inline) linkEnd(b bracket) (int, bool) {
	rest := s.text[s.i:]
	n, ok := targetEnd(rest)
	s.work -= n
	if ok {
		return s.i + n, true
	}
	if n := labelEnd(rest); n > 2 {
		s.work -= n
		if s.defs.has(rest[1 : n-1]) {
			return s.i + n, true
		}
	}
	words := strings.TrimPrefix(s.text[b.at:s.i-1], "!")[1:]
	if len(s.defs) == 0 || len(words) > 1000 {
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
