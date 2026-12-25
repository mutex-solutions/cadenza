package titleslug

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Of is a title as a file name without its ending: its letters and digits in
// any language, at most 40 characters, or "artifact" when it has none.
func Of(title string) string {
	seen := norm.NFC.String(strings.Map(dropHidden, title))
	var s []rune
	inWord := false
	for _, r := range strings.ToLowerSpecial(newerCapitals, seen) {
		switch {
		case unicode.In(r, unicode.L, unicode.N, newerLetters):
			if !inWord && len(s) > 0 {
				s = append(s, '-')
			}
			s, inWord = append(s, r), true
		case inWord && isMark(r): // a mark without its letter, as after an emoji, is left out
			s = append(s, r)
		default:
			inWord = false
		}
	}
	if end := 40; len(s) > end {
		for end > 0 && isMark(s[end]) { // a letter keeps its accents or goes whole
			end--
		}
		s = s[:end]
	}
	if out := strings.TrimRight(string(s), "-"); out != "" {
		return out
	}
	return "artifact"
}

func isMark(r rune) bool { return unicode.In(r, unicode.M, newerMarks) }

// dropHidden takes out characters that show nothing: the joiners inside
// Persian and Sinhala words, an emoji's selector, marks that turn text around.
func dropHidden(r rune) rune {
	if unicode.In(r, unicode.Cf, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point) {
		return -1
	}
	return r
}
