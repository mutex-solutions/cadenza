package kernel

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
)

// EscapeUnseen is s with \u escapes, as in a JSON string, for control
// characters, marks that turn the direction of the text around them and what
// else SeenSigns leaves out. Line breaks and tabs stay. Encoded JSON stays the
// same JSON: outside its strings it holds none of those.
func EscapeUnseen(s string) string {
	s = ReplaceUnseen(s, jsonEscape)
	if strings.IndexFunc(s, breaksText) < 0 {
		return s
	}
	var out strings.Builder
	for _, r := range s {
		if breaksText(r) {
			out.WriteString(jsonEscape(r))
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

func breaksText(r rune) bool { return r != '\n' && r != '\t' && BreaksPlainLine(r) }

// jsonEscape is r as an escape in a JSON string: two of them above U+FFFF.
func jsonEscape(r rune) string {
	if high, low := utf16.EncodeRune(r); high != unicode.ReplacementChar {
		return fmt.Sprintf(`\u%04x\u%04x`, high, low)
	}
	return fmt.Sprintf(`\u%04x`, r)
}
