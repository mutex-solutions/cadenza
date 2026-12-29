package mention

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// sideBytes is the most text kept on each side of a name.
	sideBytes = 120
	// wholeBytes is the longest side kept uncut. Earlier excerpts were cut at
	// sideBytes without a sign, up to three bytes less inside a character: a
	// side that long is a cut one.
	wholeBytes = sideBytes - utf8.UTFMax
	ellipsis   = "…"
)

// Excerpt is the Markdown around a name, to be kept for its Quote. It starts
// and ends with whole words, and says … where it leaves text out.
func Excerpt(text string, m Mention) string {
	before, after := text[:m.Start], text[m.End:]
	if len(before) > wholeBytes {
		before = ellipsis + lastWords(tail(before, wholeBytes))
	}
	if len(after) > wholeBytes {
		after = firstWords(head(after, wholeBytes)) + ellipsis
	}
	return before + text[m.Start:m.End] + after
}

// Quote is an excerpt as a sentence to read: one line of whole words without
// Markdown signs, with … where text was left out. It repairs excerpts kept
// before Excerpt did so, and never adds to their words.
func Quote(excerpt, handle string) string {
	name := "@" + handle
	excerpt = strings.ReplaceAll(excerpt, held, "")
	at, cutLeft, cutRight := place(excerpt, name)
	if at < 0 {
		return name
	}
	before, after := excerpt[:at], excerpt[at+len(name):]
	if cutLeft {
		before = lastWords(before)
	}
	if cutRight {
		after = firstWords(after)
	}
	if rest, ok := strings.CutPrefix(before, ellipsis); ok {
		before, cutLeft = rest, true
	}
	if rest, ok := strings.CutSuffix(after, ellipsis); ok {
		after, cutRight = rest, true
	}
	// The name stands aside meanwhile: its own _ and . are no signs.
	words := plain(before + held + after)
	if !strings.Contains(words, held) {
		return name
	}
	words = strings.Replace(words, held, name, 1)
	if cutLeft {
		words = ellipsis + words
	}
	if cutRight {
		words += ellipsis
	}
	return words
}

// held is a letter no text has a use for (a private one).
const held = "\uE000"

// place finds the name the excerpt was made for, and which sides of it were
// cut without a sign.
func place(excerpt, name string) (at int, left, right bool) {
	at = -1
	for from := 0; ; {
		i := strings.Index(excerpt[from:], name)
		if i < 0 {
			return at, false, false
		}
		i += from
		from = i + 1
		before, after := excerpt[:i], excerpt[i+len(name):]
		if !startsWord(excerpt, i, true) || longerName(after) {
			continue
		}
		left = len(before) > wholeBytes && !strings.HasPrefix(before, ellipsis)
		right = len(after) > wholeBytes && !strings.HasSuffix(after, ellipsis)
		if (!left || len(before) <= sideBytes) && (!right || len(after) <= sideBytes) {
			return i, left, right
		}
		if at < 0 {
			at = i
		}
	}
}

func longerName(after string) bool {
	after = strings.TrimLeft(after, "._-")
	return after != "" && isAlnum(after[0])
}

func tail(s string, n int) string {
	from := len(s) - n
	for from < len(s) && !utf8.RuneStart(s[from]) {
		from++
	}
	return s[from:]
}

// head ends after a letter with all its marks.
func head(s string, n int) string {
	for n > 0 {
		if r, _ := utf8.DecodeRuneInString(s[n:]); utf8.RuneStart(s[n]) && !unicode.IsMark(r) {
			break
		}
		n--
	}
	return s[:n]
}

// lastWords drops the piece of a word a cut text starts with.
func lastWords(s string) string {
	if r, _ := utf8.DecodeRuneInString(s); unspaced(r) {
		return strings.TrimLeftFunc(s, unicode.IsMark)
	}
	if i := strings.IndexFunc(s, unicode.IsSpace); i >= 0 {
		return strings.TrimLeftFunc(s[i:], unicode.IsSpace)
	}
	return ""
}

// firstWords drops the piece of a word a cut text ends with.
func firstWords(s string) string {
	if r, _ := utf8.DecodeLastRuneInString(strings.TrimRightFunc(s, unicode.IsMark)); unspaced(r) {
		return s
	}
	if i := strings.LastIndexFunc(s, unicode.IsSpace); i >= 0 {
		return strings.TrimRightFunc(s[:i], unicode.IsSpace)
	}
	return ""
}

// unspaced is a letter of a script that puts no spaces between words.
func unspaced(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
}

var (
	// lineSigns begin a line: quotes, headings, list items and their boxes.
	lineSigns = regexp.MustCompile(`^\s*(?:(?:>|#{1,6}(?:\s|$)|[-+*](?:\s|$)|\d{1,9}[.)](?:\s|$)|\[[ xX]\](?:\s|$))\s*)+`)
	// ruleLine is only signs: a rule, a fence, an underline or a table's second line.
	ruleLine = regexp.MustCompile("^[\\s|:=*_~`-]*$")
	fence    = regexp.MustCompile("^\\s*(?:`{3,}|~{3,})")
	links    = regexp.MustCompile(`!?\[([^\[\]]*)\](?:\((?:[^()\s]|\([^()\s]*\))*(?:\s+"[^"]*")?\)|\[[^\[\]]*\])`)
	// halfLink is what a cut leaves of a link: its end, or its beginning.
	halfLink = regexp.MustCompile(`\]\([^()\s]*\)?|!?\[([^\[\]]*)$`)
	address  = regexp.MustCompile(`<((?:https?://|mailto:)[^<>\s]*)>`)
	tags     = regexp.MustCompile(`</?[A-Za-z][^<>]*>|<!--.*?-->`)
	escapes  = regexp.MustCompile("\\\\([!-/:-@\\[-`{-~])")
	signs    = regexp.MustCompile("`+|[*_]+|~~+")
)

// Plain is a Markdown text as one line to read, without its signs.
func Plain(text string) string { return plain(text) }

// plain takes the Markdown signs off a piece of a text. The piece may begin or
// end inside bold text or a link, so a sign counts by itself.
func plain(s string) string {
	var lines []string
	for line := range strings.Lines(s) {
		line = lineSigns.ReplaceAllString(line, "")
		if ruleLine.MatchString(line) || fence.MatchString(line) && !strings.Contains(line, held) {
			continue
		}
		if row := strings.TrimSpace(line); strings.HasPrefix(row, "|") {
			line = strings.ReplaceAll(strings.Trim(row, "|"), "|", " ")
		}
		lines = append(lines, line)
	}
	s = links.ReplaceAllString(strings.Join(lines, " "), "$1")
	s = halfLink.ReplaceAllString(s, "$1")
	s = address.ReplaceAllString(s, "$1")
	s = tags.ReplaceAllString(s, "")
	s = withoutSigns(s)
	s = escapes.ReplaceAllString(s, "$1")
	return strings.Join(strings.Fields(s), " ")
}

// withoutSigns drops ` and the marks of bold, italic and struck text. A mark
// between two spaces (2 * 3) or inside a word (snake_case) is a character.
func withoutSigns(s string) string {
	var b strings.Builder
	at := 0
	for _, m := range signs.FindAllStringIndex(s, -1) {
		left, _ := utf8.DecodeLastRuneInString(s[:m[0]])
		right, _ := utf8.DecodeRuneInString(s[m[1]:])
		if s[m[0]] != '`' && (left == '\\' || inWord(left) && inWord(right) || apart(left, m[0] == 0) && apart(right, m[1] == len(s))) {
			continue
		}
		b.WriteString(s[at:m[0]])
		at = m[1]
	}
	b.WriteString(s[at:])
	return b.String()
}

func inWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func apart(r rune, edge bool) bool { return edge || unicode.IsSpace(r) }
