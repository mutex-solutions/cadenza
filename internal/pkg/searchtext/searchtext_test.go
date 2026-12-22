package searchtext

import (
	"slices"
	"strings"
	"testing"
	"testing/quick"

	"golang.org/x/text/unicode/norm"
)

func TestIndex(t *testing.T) {
	for in, want := range map[string]string{
		"":                        "",
		" -_/ ":                   "",
		"Fix checkout, fix":       "fix checkout",
		"build-1 root_cause":      "build 1 root cause",
		"Kế hoạch":                "kế ke hoạch hoach",
		"Đà Nẵng":                 "đà da nẵng nang",
		"Café cafe CAFÉ":          "café cafe",
		"Łódź smørrebrød ışık":    "łódź lodz smørrebrød smorrebrod ışık isik",
		"Αθήνα":                   "αθήνα αθηνα",
		"İstanbul":                "istanbul",
		"ẹ́kọ́":                   "ẹ́kọ́ eko",
		"日本語 テスト、ガ":               "日本語 テスト ガ",
		"がぎ":                      "がぎ",
		"한국어":                     "한국어",
		"Йогурт":                  "йогурт",
		"ที่ดี":                   "ท ด",
		"a\x00b\xffc":             "a b c",
		strings.Repeat("é", 70):   strings.Repeat("é", 64) + " " + strings.Repeat("e", 64),
		strings.Repeat("字", 3000): strings.Repeat("字", 64),
	} {
		for _, form := range []norm.Form{norm.NFC, norm.NFD} {
			if got := Index(form.String(in)); got != norm.NFC.String(want) {
				t.Errorf("Index(%+q) = %q, want %q", form.String(in), got, want)
			}
		}
	}
}

func TestName(t *testing.T) {
	for in, want := range map[string]string{
		"VM-01":                        "vm-01",
		"VM-MÜNCHEN":                   "vm-münchen\nvm-munchen",
		norm.NFD.String("Máy Đà Nẵng"): "máy đà nẵng\nmay da nang",
		"が":                            "が",
	} {
		if got := Name(in); got != want {
			t.Errorf("Name(%q) = %q, want %q", in, got, want)
		}
	}
}

// Whatever the text and the way it was typed: the words are the same, they
// split into themselves, hold no separator, and the index holds each.
func TestWordsAreStable(t *testing.T) {
	check := func(s string) bool {
		words := Words(s)
		index := strings.Fields(Index(s))
		for _, w := range words {
			if again := Words(w); len(again) != 1 || again[0] != w || !slices.Contains(index, w) {
				t.Logf("%+q in %+q splits into %+q", w, s, again)
				return false
			}
		}
		for _, w := range index {
			if strings.ContainsFunc(w, func(r rune) bool { return r < 0x80 && (r < '0' || r > '9') && (r < 'a' || r > 'z') }) {
				t.Logf("%+q holds a separator", w)
				return false
			}
		}
		return slices.Equal(words, Words(norm.NFC.String(s))) && slices.Equal(words, Words(norm.NFD.String(s)))
	}
	if err := quick.Check(check, &quick.Config{MaxCount: 5000}); err != nil {
		t.Error(err)
	}
	// Mostly letters and accents, which random runes rarely are.
	letters := []rune("aeıİIJøĐđộがカ゚ハんйИ한한Σςώ1 -\u0300\u0301\u0302\u0307\u030c\u0323\u0345\u034f\u3099")
	if err := quick.Check(func(picks []uint8) bool {
		var b strings.Builder
		for _, p := range picks {
			b.WriteRune(letters[int(p)%len(letters)])
		}
		return check(b.String())
	}, &quick.Config{MaxCount: 20000}); err != nil {
		t.Error(err)
	}
}
