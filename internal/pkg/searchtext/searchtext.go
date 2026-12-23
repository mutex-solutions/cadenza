package searchtext

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// MaxWordRunes is where a word is cut. Words match by their start, so a
// longer one is still found.
const MaxWordRunes = 64

// Words are the words of s in order, each once: runs of letters and digits,
// lowercased, with every accent composed (NFC) however it was typed.
func Words(s string) []string {
	var out list
	for _, w := range split(s) {
		out.add(w)
	}
	return out.words
}

// Index is what the search index holds for s, separated by spaces: its words
// and, after an accented one, the same word without accents. So a query word
// with accents finds only the exact word, and one without finds both.
func Index(s string) string {
	var out list
	for _, w := range split(s) {
		out.add(w)
		out.add(plain(w))
	}
	return strings.Join(out.words, " ")
}

// Name is the text a word is looked for in when it may match any part of a
// name: the name lowercased and composed, then without accents.
func Name(s string) string {
	s = lower(s)
	if p := plain(s); p != s {
		return s + "\n" + p
	}
	return s
}

type list struct {
	words []string
	seen  map[string]bool
}

func (l *list) add(w string) {
	if utf8.RuneCountInString(w) > MaxWordRunes {
		w = string([]rune(w)[:MaxWordRunes])
	}
	if l.seen[w] {
		return
	}
	if l.seen == nil {
		l.seen = map[string]bool{}
	}
	l.seen[w] = true
	l.words = append(l.words, w)
}

// lower composes s before lowercasing, so İ is one letter however it was
// typed, and after, as a few letters compose only in lowercase (ǰ).
func lower(s string) string {
	if ascii(s) {
		return strings.ToLower(s)
	}
	return norm.NFC.String(strings.ToLower(norm.NFC.String(s)))
}

// split cuts lowercased s at everything that is not a letter or a digit. An
// accent with no composed form (ẹ́) stays on its letter. The vowel signs of
// other scripts (Thai, Hindi) split words, as they always have here.
func split(s string) []string {
	s = lower(s)
	var out []string
	start := -1
	for i, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 && !accent(r) {
			out = append(out, s[start:i])
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

// plain is lowercased s without the accents of Latin and Greek letters. In
// other scripts a mark makes another letter (が is not か, й is not и), so
// they are left as they are.
func plain(s string) string {
	if ascii(s) {
		return s
	}
	var b strings.Builder
	drop := false // the last letter was Latin or Greek
	for _, r := range norm.NFD.String(s) {
		if accent(r) {
			if !drop {
				b.WriteRune(r)
			}
			continue
		}
		drop = unicode.In(r, unicode.Latin, unicode.Greek)
		if p, ok := strokes[r]; ok {
			r = p
		}
		b.WriteRune(r)
	}
	return norm.NFC.String(b.String())
}

// strokes are letters Unicode does not split into a letter and an accent.
var strokes = map[rune]rune{'đ': 'd', 'ł': 'l', 'ø': 'o', 'ı': 'i'}

// accent is whether r is in Unicode's block of combining accents.
func accent(r rune) bool { return r >= 0x300 && r <= 0x36F }

func ascii(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
