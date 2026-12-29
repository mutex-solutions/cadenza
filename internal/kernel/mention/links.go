package mention

import (
	"strings"
	"unicode"
)

// labels are the names a text gives to addresses, as in "[mai]: https://…".
type labels map[string]bool

// CommonMark compares labels by full case folding. Expand the Unicode
// CaseFolding.txt F mappings first: SimpleFold only handles single runes.
var labelExpansions = strings.NewReplacer(
	"ß", "ss", "İ", "i̇", "ŉ", "ʼn", "ǰ", "ǰ", "ΐ", "ΐ", "ΰ", "ΰ",
	"և", "եւ", "ẖ", "ẖ", "ẗ", "ẗ", "ẘ", "ẘ", "ẙ", "ẙ", "ẚ", "aʾ",
	"ẞ", "ss", "ὐ", "ὐ", "ὒ", "ὒ", "ὔ", "ὔ", "ὖ", "ὖ", "ᾀ", "ἀι",
	"ᾁ", "ἁι", "ᾂ", "ἂι", "ᾃ", "ἃι", "ᾄ", "ἄι", "ᾅ", "ἅι", "ᾆ", "ἆι",
	"ᾇ", "ἇι", "ᾈ", "ἀι", "ᾉ", "ἁι", "ᾊ", "ἂι", "ᾋ", "ἃι", "ᾌ", "ἄι",
	"ᾍ", "ἅι", "ᾎ", "ἆι", "ᾏ", "ἇι", "ᾐ", "ἠι", "ᾑ", "ἡι", "ᾒ", "ἢι",
	"ᾓ", "ἣι", "ᾔ", "ἤι", "ᾕ", "ἥι", "ᾖ", "ἦι", "ᾗ", "ἧι", "ᾘ", "ἠι",
	"ᾙ", "ἡι", "ᾚ", "ἢι", "ᾛ", "ἣι", "ᾜ", "ἤι", "ᾝ", "ἥι", "ᾞ", "ἦι",
	"ᾟ", "ἧι", "ᾠ", "ὠι", "ᾡ", "ὡι", "ᾢ", "ὢι", "ᾣ", "ὣι", "ᾤ", "ὤι",
	"ᾥ", "ὥι", "ᾦ", "ὦι", "ᾧ", "ὧι", "ᾨ", "ὠι", "ᾩ", "ὡι", "ᾪ", "ὢι",
	"ᾫ", "ὣι", "ᾬ", "ὤι", "ᾭ", "ὥι", "ᾮ", "ὦι", "ᾯ", "ὧι", "ᾲ", "ὰι",
	"ᾳ", "αι", "ᾴ", "άι", "ᾶ", "ᾶ", "ᾷ", "ᾶι", "ᾼ", "αι", "ῂ", "ὴι",
	"ῃ", "ηι", "ῄ", "ήι", "ῆ", "ῆ", "ῇ", "ῆι", "ῌ", "ηι", "ῒ", "ῒ",
	"ΐ", "ΐ", "ῖ", "ῖ", "ῗ", "ῗ", "ῢ", "ῢ", "ΰ", "ΰ", "ῤ", "ῤ",
	"ῦ", "ῦ", "ῧ", "ῧ", "ῲ", "ὼι", "ῳ", "ωι", "ῴ", "ώι", "ῶ", "ῶ",
	"ῷ", "ῶι", "ῼ", "ωι", "ﬀ", "ff", "ﬁ", "fi", "ﬂ", "fl", "ﬃ", "ffi",
	"ﬄ", "ffl", "ﬅ", "st", "ﬆ", "st", "ﬓ", "մն", "ﬔ", "մե", "ﬕ", "մի",
	"ﬖ", "վն", "ﬗ", "մխ",
)

func labelKey(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.Map(func(r rune) rune {
		// Use the largest rune in each simple folding cycle.
		for next := unicode.SimpleFold(r); next > r; next = unicode.SimpleFold(r) {
			r = next
		}
		return r
	}, labelExpansions.Replace(s))
}

func (d labels) has(s string) bool { return len(d) > 0 && d[labelKey(s)] }

// take reads the definitions a paragraph begins with and blanks them out.
func (d labels) take(b block) block {
	at, next := 0, 0
	for work := 1<<16 + 32*len(b.text); ; {
		label, end, goesOn, looked, ok := definition(b.text[next:])
		if work -= looked; work < 0 {
			at = len(b.text) // made to take long: no names here
			break
		}
		if !ok {
			break
		}
		d[labelKey(label)] = true
		at, next = next+end, next+goesOn
	}
	b.text = strings.Repeat(" ", at) + b.text[at:]
	return b
}

// definition reads "[label]: address "title"" with the end of its line.
// The next one is looked for from goesOn: the server renderer also takes one
// right behind a title on its own line that turned out to be none, and then
// draws nothing of that line. looked is how far it looked for the end of a
// title in vain.
func definition(s string) (label string, end, goesOn, looked int, ok bool) {
	i := skipSpace(s, 0)
	n := labelEnd(s[i:], len(s))
	if n == 0 || !strings.HasPrefix(s[i+n:], ":") {
		return "", 0, 0, 0, false
	}
	label = s[i+1 : i+n-1]
	i = skipSpace(s, i+n+1)
	from := i
	if i, ok = angledEnd(s, from); !ok && strings.HasPrefix(s[from:], "<") {
		return "", 0, 0, 0, false
	} else if !ok {
		i = wordEnd(s, from) // brackets need no pairs here
	}
	if i == from || strings.Trim(label, space) == "" {
		return "", 0, 0, 0, false
	}
	title, closed := titleEnd(s, i)
	if !closed {
		looked = len(s)
	}
	if title > i {
		if end, ok = lineEnd(s, title); ok {
			return label, end, end, looked, true
		}
	}
	end, ok = lineEnd(s, i)
	return label, end, max(end, title), looked, ok
}

// lineEnd is the start of the next line when only space is left on this one.
func lineEnd(s string, i int) (int, bool) {
	rest, _, more := strings.Cut(s[i:], "\n")
	end := i + len(rest)
	if more {
		end++
	}
	return end, strings.Trim(rest, space) == ""
}

// maxLabel is how long the label of a link may be. A definition's may be
// longer: nothing can link to it, but the page doesn't show it.
const maxLabel = 1000

// labelEnd is the length of the "[label]" s begins with, or 0 when its label
// is longer than most.
func labelEnd(s string, most int) int {
	for i := 1; i < len(s) && i <= most && s[0] == '['; i++ {
		switch s[i] {
		case '\\':
			i++
		case '[':
			return 0
		case ']':
			return i + 1
		}
	}
	return 0
}

// targetEnd is the length of the "(address "title")" s begins with.
func targetEnd(s string) (int, bool) {
	if !strings.HasPrefix(s, "(") {
		return 0, false
	}
	i := skipSpace(s, 1)
	if strings.HasPrefix(s[i:], ")") {
		return i + 1, true
	}
	i, ok := addressEnd(s, i)
	if !ok {
		return i, false
	}
	title, closed := titleEnd(s, i)
	if !closed {
		return len(s), false
	}
	i = skipSpace(s, title)
	return min(i+1, len(s)), strings.HasPrefix(s[i:], ")")
}

// addressEnd is where the address at s[i:] ends: in angle brackets, or up to
// a space or the bracket that ends the link.
func addressEnd(s string, i int) (int, bool) {
	if strings.HasPrefix(s[i:], "<") {
		return angledEnd(s, i)
	}
	from, depth := i, 0
	for ; i < len(s) && skipSpace(s, i) == i; i++ {
		switch s[i] {
		case '\\':
			if i+1 < len(s) && isPunct(s[i+1]) {
				i++
			}
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return i, i > from
			}
			depth--
		}
	}
	return min(i, len(s)), i > from
}

// angledEnd is where the "<address>" at s[i:] ends, or how far it looked.
func angledEnd(s string, i int) (int, bool) {
	if !strings.HasPrefix(s[i:], "<") {
		return i, false
	}
	for i++; i < len(s) && s[i] != '\n'; i++ {
		switch s[i] {
		case '\\':
			i++
		case '>':
			return i + 1, true
		}
	}
	return min(i, len(s)), false
}

func wordEnd(s string, i int) int {
	if n := strings.IndexAny(s[i:], " \t\r\n"); n >= 0 {
		return i + n
	}
	return len(s)
}

// titleEnd is where the title after an address ends, or i without one. closed
// is false when one begins and never ends.
func titleEnd(s string, i int) (end int, closed bool) {
	at := skipSpace(s, i)
	if at == i || at >= len(s) || strings.IndexByte(`"'(`, s[at]) < 0 {
		return i, true
	}
	last := s[at]
	if last == '(' {
		last = ')'
	}
	for j := at + 1; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case last:
			return j + 1, true
		}
	}
	return i, false
}
