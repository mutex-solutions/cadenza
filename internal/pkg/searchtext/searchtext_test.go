package searchtext

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/quick"

	"golang.org/x/text/unicode/norm"
)

// The cases in testdata/words.json are checked here and by the apps' own copy
// of these rules, so the two cannot drift apart.
func cases(t *testing.T) (index, name map[string]string) {
	t.Helper()
	raw, err := os.ReadFile("testdata/words.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct{ Index, Name map[string]string }
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Index) == 0 || len(c.Name) == 0 {
		t.Fatal("testdata/words.json has no cases")
	}
	return c.Index, c.Name
}

func TestIndex(t *testing.T) {
	index, _ := cases(t)
	index["a\xffb"] = "a b"
	index[strings.Repeat("é", 70)] = strings.Repeat("é", 64) + " " + strings.Repeat("e", 64)
	index[strings.Repeat("字", 3000)] = strings.Repeat("字", 64)
	for in, want := range index {
		for _, form := range []norm.Form{norm.NFC, norm.NFD} {
			if got := Index(form.String(in)); got != norm.NFC.String(want) {
				t.Errorf("Index(%+q) = %q, want %q", form.String(in), got, want)
			}
		}
	}
}

func TestName(t *testing.T) {
	_, name := cases(t)
	for in, want := range name {
		for _, form := range []norm.Form{norm.NFC, norm.NFD} {
			if got := Name(form.String(in)); got != norm.NFC.String(want) {
				t.Errorf("Name(%+q) = %q, want %q", form.String(in), got, want)
			}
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
