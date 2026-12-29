package kernel

import (
	"slices"
	"strings"
	"unicode"
)

const (
	zeroWidthSpace   = '\u200b'
	nonJoiner        = '\u200c'
	joiner           = '\u200d'
	mongolianVowel   = '\u180e' // separates a last vowel from its word
	brailleBlank     = '\u2800'
	musicalBlank     = '\U0001d159'
	emojiStyle       = '\ufe0f'
	informationEmoji = '\u2139' // ℹ is a letter to Unicode, and an emoji with emojiStyle
)

// joining are the scripts whose letters take a joiner or a non-joiner to look
// right, as in the Persian می‌خواهم and the Sinhala ශ්‍රී.
var joining = []*unicode.RangeTable{
	unicode.Arabic, unicode.Syriac, unicode.Mandaic, unicode.Nko, unicode.Adlam, unicode.Hanifi_Rohingya, unicode.Mongolian,
	unicode.Phags_Pa, unicode.Devanagari, unicode.Bengali, unicode.Gurmukhi, unicode.Gujarati, unicode.Oriya, unicode.Tamil,
	unicode.Telugu, unicode.Kannada, unicode.Malayalam, unicode.Sinhala, unicode.Tibetan, unicode.Myanmar, unicode.Khmer,
	unicode.Balinese, unicode.Javanese, unicode.Sundanese, unicode.Meetei_Mayek, unicode.Chakma, unicode.Newa, unicode.Grantha,
	unicode.Tirhuta, unicode.Brahmi, unicode.Sharada, unicode.Modi,
}

// spaceless are the scripts whose keyboards put a space of no width between words.
var spaceless = []*unicode.RangeTable{unicode.Khmer, unicode.Lao, unicode.Myanmar, unicode.Thai}

// styled are the scripts with letters that have a second shape, chosen by a variation selector.
var styled = []*unicode.RangeTable{unicode.Han, unicode.Myanmar, unicode.Phags_Pa, unicode.Manichaean}

// flags are the only emoji spelled with tag characters: England, Scotland and Wales.
var flags = [][]rune{tagged("gbeng"), tagged("gbsct"), tagged("gbwls")}

func tagged(region string) []rune {
	out := []rune{'\U0001f3f4'}
	for _, r := range region {
		out = append(out, 0xe0000+r)
	}
	return append(out, '\U000e007f')
}

// SeenSigns is s without the characters nobody sees, and without the blanks
// that are no spaces. What a language or an emoji needs stays where it needs it.
func SeenSigns(s string) string {
	return ReplaceUnseen(s, func(rune) string { return "" })
}

// ReplaceUnseen is s with what instead gives for each character that SeenSigns
// leaves out.
func ReplaceUnseen(s string, instead func(rune) string) string {
	if strings.IndexFunc(s, hides) < 0 {
		return s
	}
	rs := []rune(s)
	var seen kept
	var out strings.Builder
	for i := 0; i < len(rs); i++ {
		if n := flagAt(rs[i:]); n > 0 {
			for _, r := range rs[i : i+n] {
				seen.add(r)
			}
			out.WriteString(string(rs[i : i+n]))
			i += n - 1
			continue
		}
		next := rune(-1)
		if i+1 < len(rs) {
			next = rs[i+1]
		}
		if hides(rs[i]) && !needed(seen, rs[i], next) {
			out.WriteString(instead(rs[i]))
			continue
		}
		seen.add(rs[i])
		out.WriteRune(rs[i])
	}
	return out.String()
}

// kept is what needed knows of the text that stays so far: whether there is
// any, its last character, and the letter the marks at its end stand on. The
// letter is 0 straight after a character nobody sees, so two never follow each
// other. A text of any length is read once with it.
type kept struct {
	any          bool
	last, letter rune
}

func (k *kept) add(r rune) {
	switch {
	case hides(r) && !unicode.Is(unicode.Variation_Selector, r):
		k.letter = 0
	case !unicode.Is(unicode.M, r):
		k.letter = r
	}
	k.any, k.last = true, r
}

func flagAt(rs []rune) int {
	for _, f := range flags {
		if len(rs) >= len(f) && slices.Equal(rs[:len(f)], f) {
			return len(f)
		}
	}
	return 0
}

// hides reports a character that shows nothing by itself.
func hides(r rune) bool {
	if unicode.Is(unicode.Prepended_Concatenation_Mark, r) {
		return false // a number sign, drawn around its digits
	}
	return r == brailleBlank || r == musicalBlank ||
		unicode.In(r, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector)
}

// needed reports whether a language or an emoji needs r between before and next.
func needed(before kept, r, next rune) bool {
	if !before.any {
		return false
	}
	last, letter := before.last, before.letter
	if unicode.Is(unicode.Variation_Selector, r) {
		return takesStyle(last, r)
	}
	switch r {
	case joiner:
		return unicode.In(letter, joining...) || isEmoji(last) && isEmoji(next)
	case nonJoiner:
		// A vowel sign cut off (क्‌) may end a word; other letters need a next one.
		return between(letter, next, joining) || unicode.Is(unicode.Mn, last) && unicode.In(last, joining...)
	case zeroWidthSpace:
		return between(letter, next, spaceless)
	case mongolianVowel:
		return unicode.Is(unicode.Mongolian, letter) && unicode.Is(unicode.Mongolian, next)
	}
	return false
}

// between reports two parts of words, one of them in one of the scripts.
func between(letter, next rune, scripts []*unicode.RangeTable) bool {
	return unicode.In(letter, unicode.L, unicode.N) && unicode.In(next, unicode.L, unicode.M, unicode.N) &&
		(unicode.In(letter, scripts...) || unicode.In(next, scripts...))
}

// takesStyle reports whether a variation selector straight after last changes how it looks.
func takesStyle(last, selector rune) bool {
	switch {
	case hides(last):
		return false
	case selector < '\ufe00': // the Mongolian ones
		return unicode.Is(unicode.Mongolian, last)
	case selector > emojiStyle:
		return unicode.Is(unicode.Han, last)
	}
	return last == informationEmoji || unicode.In(last, unicode.S, unicode.P, unicode.N) || unicode.In(last, styled...)
}

// isEmoji reports a part an emoji sequence is joined from.
func isEmoji(r rune) bool { return r == emojiStyle || unicode.In(r, unicode.So, unicode.Sk) }
