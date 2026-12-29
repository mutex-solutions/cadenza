package kernel

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Quoted is text somebody else wrote, to stand after words that say whose it
// is: every line but the first starts with "> ", so no line of it reads as
// said by anybody else.
func Quoted(s string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), "\r\n", "\n")
	return strings.ReplaceAll(strings.Map(func(r rune) rune {
		if endsLine(r) {
			return '\n'
		}
		return r
	}, s), "\n", "\n> ")
}

// OneLine is a name, a heading or a table cell that somebody else may have
// written, to stand on a line with Cadenza's own words: line breaks become one
// space, other control characters and marks that turn the direction of the text
// U+FFFD, and characters nobody sees are left out. A tab stays. With a limit
// above 0 it has at most that many characters, and one cut ends with "…".
func OneLine(s string, limit int) string {
	var out strings.Builder
	broke := false
	for _, r := range s {
		if startsNewLine(r) {
			broke = true
			continue
		}
		if broke && out.Len() > 0 {
			out.WriteByte(' ')
		}
		broke = false
		if r != '\t' && BreaksPlainLine(r) {
			r = unicode.ReplacementChar
		}
		out.WriteRune(r)
	}
	line := SeenSigns(out.String())
	if limit > 0 && utf8.RuneCountInString(line) > limit {
		return ClipChars(line, limit-1) + "…"
	}
	return line
}

// startsNewLine reports a character that some program takes for a line break.
func startsNewLine(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x84, 0x85, 0x8d, 0x2028, 0x2029:
		return true
	}
	return false
}

// endsLine reports a character after which a line of quoted text is marked
// again: a terminal may move to another line for any control character.
func endsLine(r rune) bool { return startsNewLine(r) || r != '\t' && unicode.IsControl(r) }
