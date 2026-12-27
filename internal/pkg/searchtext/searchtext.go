package searchtext

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// MaxWordRunes is where a word is cut. Words match by their start, so a
// longer one is still found.
const MaxWordRunes = 64

// MaxPieces is how many pieces of a query word are looked for.
const MaxPieces = 16

// Words are the words of s in order, each once: runs of letters, digits and
// symbols, lowercased, with every accent composed (NFC) however it was typed.
func Words(s string) []string {
	var out list
	for _, w := range split(s) {
		out.add(w)
	}
	return out.words
}

// Index is what the search index holds for s, separated by spaces: its words
// and, after an accented one, the same word without accents. So a query word
// with accents keeps its tone, and one without finds both. Where a
// script writes no spaces between words, it holds every two neighbouring
// letters instead, and the last letter alone.
func Index(s string) string { return strings.Join(IndexParts(s, math.MaxInt), "") }

// IndexParts is Index in parts of at most limit bytes, which must be a few
// thousand. Every query word that s has is whole in one of them: where a part
// ends inside a run, the next one starts with the words before again.
func IndexParts(s string, limit int) []string {
	var parts []string
	var part list
	for _, run := range split(s) {
		var before []string // the last words of the run
		letters := 0        // in before
		for _, w := range tokens(run, true) {
			if len(part.words) > 0 && part.size+2*(len(w)+1) > limit {
				parts = append(parts, strings.Join(part.words, " "))
				part = list{}
				for _, b := range before {
					part.addBoth(b)
				}
			}
			part.addBoth(w)
			// A letter is in three words at most: two pairs, and one of its own.
			before, letters = append(before, w), letters+wordRunes(w)
			for letters-wordRunes(before[0]) >= 3*MaxWordRunes {
				before, letters = before[1:], letters-wordRunes(before[0])
			}
		}
	}
	if len(part.words) > 0 {
		parts = append(parts, strings.Join(part.words, " "))
	}
	return parts
}

func wordRunes(w string) int { return min(utf8.RuneCountInString(w), MaxWordRunes) }

// Pieces are what to look for in the index to find a query word: each must
// start a word there. None when the word has nothing the index holds.
func Pieces(word string) []string {
	var out list
	for _, run := range split(word) {
		for _, w := range tokens(run, false) {
			out.add(w)
		}
	}
	return out.words[:min(len(out.words), MaxPieces)]
}

// Has is whether index, made by Index, has the query word.
func Has(index, word string) bool {
	pieces := Pieces(word)
	for _, p := range pieces {
		if starts(index, p) {
			continue
		}
		if other := OtherTonePosition(p); other == "" || !starts(index, other) {
			return false
		}
	}
	return len(pieces) > 0
}

func starts(index, p string) bool {
	return strings.HasPrefix(index, p) || strings.Contains(index, " "+p)
}

// Name is the text a word is looked for in when it may match any part of a
// name: the name lowercased and composed, then without accents.
func Name(s string) string {
	s = Lower(s)
	if p := plain(s); p != s {
		out := s + "\n" + p
		for _, w := range Words(s) {
			if other := OtherTonePosition(w); other != "" {
				out += "\n" + other
			}
		}
		return out
	}
	return s
}

// Plain is s lowercased, with plain letters for accented Latin and Greek ones.
func Plain(s string) string { return plain(Lower(s)) }

type list struct {
	words []string
	seen  map[string]bool
	size  int // bytes, with a space after each word
}

// addBoth adds w and w without its accents.
func (l *list) addBoth(w string) {
	l.add(w)
	l.add(plain(w))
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
	l.size += len(w) + 1
}

// Lower lowercases s the way every word is. It composes s before lowercasing, so İ is one letter however it was
// typed, and after, as a few letters compose only in lowercase (ǰ).
func Lower(s string) string {
	if ascii(s) {
		return strings.ToLower(s)
	}
	return norm.NFC.String(strings.ToLower(norm.NFC.String(s)))
}

// split cuts lowercased s at everything that is not a letter, a digit or a
// symbol such as an emoji. A mark stays on its letter: an accent with no
// composed form (ẹ́), a vowel or tone sign (Thai, Hindi).
func split(s string) []string {
	s = Lower(s)
	var out []string
	start := -1
	for i, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || symbol(r) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 && !mark(r) {
			out = append(out, s[start:i])
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

// tokens are the words the index holds for a run, or the ones a query looks
// for. Letters of scripts with spaces stay together. Every other letter makes
// a pair with each neighbour; a pair is found by its first letter too, so
// only the last letter of a run is also a word of its own.
func tokens(run string, index bool) []string {
	if !strings.ContainsFunc(run, dense) {
		return []string{run}
	}
	letters := lettersOf(run)
	var out []string
	// The letters that stay together so far are run[word:end]: cut from the
	// run at once, as a run may be a whole file.
	word, end := 0, 0
	for i, l := range letters {
		alone, last := dense(first(l)), i == len(letters)-1
		end += len(l)
		if alone {
			word = end
		}
		nextAlone := !last && dense(first(letters[i+1]))
		if word < end && (last || nextAlone) {
			out = append(out, run[word:end])
			word = end
		}
		if last && alone && (index || i == 0) {
			out = append(out, l)
		}
		if !last && (alone || nextAlone) {
			out = append(out, l+letters[i+1])
		}
	}
	return out
}

// lettersOf splits a run into its letters, each with its marks.
func lettersOf(run string) []string {
	var out []string
	start := 0
	for i, r := range run {
		if i > 0 && !mark(r) {
			out = append(out, run[start:i])
			start = i
		}
	}
	return append(out, run[start:])
}

func first(s string) rune {
	r, _ := utf8.DecodeRuneInString(s)
	return r
}

// dense is whether r is of a script written without spaces between words, or
// a symbol. The marks listed belong to Japanese; Unicode gives them no script.
func dense(r rune) bool {
	if r < utf8.RuneSelf {
		return false
	}
	switch r {
	case '〆', 'ー', 'ｰ', 'ﾞ', 'ﾟ':
		return true
	}
	return symbol(r) || unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Bopomofo,
		unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
}

// symbol is an emoji or another pictorial sign, but not the one that stands
// for broken text.
func symbol(r rune) bool { return unicode.Is(unicode.So, r) && r != utf8.RuneError }

// mark is whether r belongs to the letter before it. A variation selector
// only picks how a sign is drawn.
func mark(r rune) bool {
	return unicode.In(r, unicode.Mn, unicode.Mc) && !unicode.Is(unicode.Variation_Selector, r)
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
