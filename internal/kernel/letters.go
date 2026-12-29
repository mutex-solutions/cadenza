package kernel

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A character as people see it can be several of Unicode's: a letter with its
// accents, a flag, a family joined from four people. The apps count and cut
// texts the same way (app-transport/src/letters.ts), and both sides test
// testdata/letters.json.

// SeenLength is how many characters people see in s.
func SeenLength(s string) int {
	n := 0
	for s != "" {
		s = s[letterEnd(s):]
		n++
	}
	return n
}

// titleBytes is how many bytes a title may take for each character it may
// have. A family with four skin colours takes 41, a letter with its accents
// at most a few, so only a title made to be large is stopped by it.
const titleBytes = 16

// CheckTitle refuses a title of more than limit characters, as people see
// them, or of far more bytes than so many characters need. field names it in
// the error.
func CheckTitle(field, v string, limit int) error {
	if err := checkStorable(field, v); err != nil {
		return err
	}
	if n := SeenLength(v); n > limit {
		return Invalid("%s is too long (%d characters; the limit is %d)", field, n, limit)
	}
	if most := limit * titleBytes; len(v) > most {
		return Invalid("%s is too long (%d bytes; the limit is %d)", field, len(v), most)
	}
	return nil
}

// ClipTitle is the longest start of v that CheckTitle takes.
func ClipTitle(v string, limit int) string {
	return clip(v, limit, limit*titleBytes, func(string) int { return 1 })
}

// ClipChars is the start of v in at most limit of Unicode's characters. It
// ends after a whole character as people see it.
func ClipChars(v string, limit int) string {
	return clip(v, limit, math.MaxInt, utf8.RuneCountInString)
}

// ClipBytes is ClipChars for a limit in bytes.
func ClipBytes(v string, limit int) string {
	if len(v) <= limit {
		return v
	}
	return clip(v, math.MaxInt, limit, utf8.RuneCountInString)
}

// clip keeps the characters of v whose counts add up to at most limit, in at
// most size bytes. A first character that is larger is cut inside, so that a
// text never loses all its words.
func clip(v string, limit, size int, count func(letter string) int) string {
	n := 0
	for at := 0; at < len(v); {
		end := at + letterEnd(v[at:])
		if n += count(v[at:end]); n <= limit && end <= size {
			at = end
			continue
		}
		if at > 0 {
			return v[:at]
		}
		n = 0
		for i, r := range v {
			if n == limit || i+utf8.RuneLen(r) > size {
				return v[:i]
			}
			n++
		}
	}
	return v
}

// letterEnd is where the first character of s ends, as people see it: after
// its accents and other marks, and after what is joined to it. These are
// Unicode's rules for text segmentation (UAX 29) as far as people write them.
func letterEnd(s string) int {
	r, end := utf8.DecodeRuneInString(s)
	switch {
	case r == '\r' && strings.HasPrefix(s[end:], "\n"):
		return end + 1
	case unicode.IsControl(r) || r == '\u2028' || r == '\u2029':
		return end
	case r < utf8.RuneSelf && (len(s) == end || s[end] < utf8.RuneSelf):
		return end // most text
	case isRegion(r): // two make a flag
		if next, size := utf8.DecodeRuneInString(s[end:]); isRegion(next) {
			end += size
		}
	case isHangul(r):
		end = syllableEnd(s)
	case joinsNext(r):
		end = conjunctEnd(s, end)
	case isPictograph(r):
		return pictureEnd(s, end)
	}
	end, _ = marksEnd(s, end)
	return end
}

// marksEnd is where the marks end that begin at s[at:], and whether the last
// one joins what follows.
func marksEnd(s string, at int) (end int, joins bool) {
	for i, r := range s[at:] {
		if !belongsBefore(r) {
			return at + i, joins
		}
		joins = r == joiner
	}
	return len(s), joins
}

// pictureEnd is the end of an emoji, which others may be joined to.
func pictureEnd(s string, at int) int {
	for {
		end, joins := marksEnd(s, at)
		next, size := utf8.DecodeRuneInString(s[end:])
		if !joins || !isPictograph(next) {
			return end
		}
		at = end + size
	}
}

// syllableEnd is the end of a Korean syllable, also one written in its parts:
// first consonants, a syllable, vowels, last consonants.
func syllableEnd(s string) int {
	last := 0
	for i, r := range s {
		part := hangulPart(r)
		if part < last || part == wholeSyllable && last == wholeSyllable {
			return i
		}
		last = part
	}
	return len(s)
}

func isHangul(r rune) bool { return hangulPart(r) >= 0 }

const wholeSyllable = 1

func hangulPart(r rune) int {
	switch {
	case within(r, 0x1100, 0x115f) || within(r, 0xa960, 0xa97c):
		return 0
	case within(r, 0xac00, 0xd7a3):
		return wholeSyllable
	case within(r, 0x1160, 0x11a7) || within(r, 0xd7b0, 0xd7c6):
		return 2
	case within(r, 0x11a8, 0x11ff) || within(r, 0xd7cb, 0xd7fb):
		return 3
	}
	return -1
}

// conjunctEnd is the end of Indian consonants drawn as one: between two stands
// the sign that takes the vowel from the first.
func conjunctEnd(s string, at int) int {
	for {
		next, size := utf8.DecodeRuneInString(s[at:])
		end := at
		if strings.ContainsRune(underDots, next) {
			end += size
			next, size = utf8.DecodeRuneInString(s[end:])
		}
		if !strings.ContainsRune(vowelKillers, next) {
			return at
		}
		end += size
		next, size = utf8.DecodeRuneInString(s[end:])
		if next == joiner {
			end += size
			next, size = utf8.DecodeRuneInString(s[end:])
		}
		if !joinsNext(next) {
			return at
		}
		at = end + size
	}
}

const (
	underDots    = "\u093c\u09bc\u0abc\u0b3c\u0c3c"
	vowelKillers = "\u094d\u09cd\u0acd\u0b4d\u0c4d\u0d4d"
)

// joinsNext reports a consonant of the scripts that draw several as one.
func joinsNext(r rune) bool {
	return within(r, 0x0915, 0x0939) || within(r, 0x0958, 0x095f) || within(r, 0x0978, 0x097f) || // Devanagari
		within(r, 0x0995, 0x09b9) || within(r, 0x09dc, 0x09df) || within(r, 0x09f0, 0x09f1) || // Bengali
		within(r, 0x0a95, 0x0ab9) || r == 0x0af9 || // Gujarati
		within(r, 0x0b15, 0x0b39) || within(r, 0x0b5c, 0x0b5f) || r == 0x0b71 || // Odia
		within(r, 0x0c15, 0x0c39) || within(r, 0x0c58, 0x0c5a) || // Telugu
		within(r, 0x0d15, 0x0d3a) // Malayalam
}

// belongsBefore reports a sign that is part of the character before it.
func belongsBefore(r rune) bool {
	return r >= 0x300 && (unicode.Is(unicode.M, r) || r == nonJoiner || r == joiner ||
		r == 0x0e33 || r == 0x0eb3 || // the Thai and Lao am
		within(r, 0xff9e, 0xff9f) || // the narrow Japanese voice marks
		within(r, 0x1f3fb, 0x1f3ff) || // skin colours
		within(r, 0xe0020, 0xe007f)) // the letters in the flags of England, Scotland and Wales
}

func isRegion(r rune) bool { return within(r, 0x1f1e6, 0x1f1ff) }

// isPictograph reports a sign that emoji are joined from.
func isPictograph(r rune) bool { return r >= 0xa9 && unicode.Is(pictographs, r) }

var pictographs = &unicode.RangeTable{
	R16: []unicode.Range16{
		{0xa9, 0xa9, 1}, {0xae, 0xae, 1}, {0x203c, 0x203c, 1}, {0x2049, 0x2049, 1}, {0x2122, 0x2122, 1}, {0x2139, 0x2139, 1},
		{0x2190, 0x21ff, 1}, {0x2300, 0x23ff, 1}, {0x24c2, 0x24c2, 1}, {0x25a0, 0x27bf, 1}, {0x2900, 0x297f, 1}, {0x2b00, 0x2bff, 1},
		{0x3030, 0x3030, 1}, {0x303d, 0x303d, 1}, {0x3297, 0x3297, 1}, {0x3299, 0x3299, 1},
	},
	R32:         []unicode.Range32{{0x1f000, 0x1f1e5, 1}, {0x1f200, 0x1f3fa, 1}, {0x1f400, 0x1faff, 1}}, // not the flags' letters, nor the skin colours
	LatinOffset: 2,
}

func within(r, first, last rune) bool { return r >= first && r <= last }
