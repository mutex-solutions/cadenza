package searchtext

import (
	"encoding/json"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/quick"
	"unicode/utf8"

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
	index[strings.Repeat("字", 3000)] = "字字 字"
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
			if again := Words(w); len(again) != 1 || again[0] != w || !Has(strings.Join(index, " "), w) {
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
	letters := []rune("日本語ーที่กิ๊🚀°\ufe0faeıİIJøĐđộがカ゚ハんйИ한한Σςώ1 -\u0300\u0301\u0302\u0307\u030c\u0323\u0345\u034f\u3099")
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

// A word is found wherever it stands in text without spaces, and only there.
func TestHasInsideARun(t *testing.T) {
	for _, c := range []struct {
		text, word string
		want       bool
	}{
		{"北京会议草稿", "会议", true}, {"北京会议草稿", "议", true}, {"北京会议草稿", "稿", true}, {"北京会议草稿", "会草", false},
		{"北京会议草稿", "京会议", true}, {"东京都", "京东", false},
		{"日本語テスト", "本語", true}, {"日本語テスト", "テスト", true}, {"サーバー設定", "バー", true}, {"がぎぐ", "き", false},
		{"ฉันกินข้าวแล้ว", "ข้าว", true}, {"ฉันกินข้าวแล้ว", "กิน", true}, {"ฉันกินข้าวแล้ว", "กินข", true}, {"ฉันกินข้าวแล้ว", "ขาว", false},
		{"2026年12月", "12月", true}, {"2026年12月", "2026年1", true}, {"12月", "3月", false},
		{"Kế hoạch", "hoach", true}, {"Kế hoạch", "oach", false}, {"خطة الإطلاق", "الإط", true}, {"خطة الإطلاق", "طلاق", false},
		{"ship it 🚀🔥", "🔥", true}, {"ship it 🚀🔥", "🚀", true}, {"ship it", "🚀", false}, {"❤️", "❤", true}, {"👍", "👍🏽", true},
		{"100% done", "%", false}, {"", "%", false}, {"x", "", false},
	} {
		if got := Has(Index(c.text), c.word); got != c.want {
			t.Errorf("%q has %q: %v, want %v (index %q, pieces %q)", c.text, c.word, got, c.want, Index(c.text), Pieces(c.word))
		}
	}
}

// Letters that stay together, right before or after one that stands alone, are
// one word, with their marks.
func TestIndexWhereScriptsMeet(t *testing.T) {
	for in, want := range map[string]string{
		"ab水":     "ab b水 水",
		"水ab":     "水a ab",
		"ab水cd":   "ab b水 水c cd",
		"a水b火c":   "a a水 水b b b火 火c c",
		"ẹ́x水":    "ẹ́x ex x水 水",
		"水":       "水",
		"abc12水火": "abc12 2水 水火 火",
	} {
		if got := Index(in); got != want {
			t.Errorf("Index(%q) = %q, want %q", in, got, want)
		}
	}
}

// longRun is text without a space: n letters that stay together, then one of
// a script that writes none.
func longRun(n int) string { return strings.Repeat("a", n) + "水" }

// Twice the text costs about twice the memory, not four times.
func TestALongRunIsReadOnce(t *testing.T) {
	allocated := func(n int) uint64 {
		text := longRun(n)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		Index(text)
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	if one, two := allocated(20_000), allocated(40_000); two > 3*one {
		t.Errorf("20,000 letters take %d bytes, 40,000 take %d", one, two)
	}
}

func BenchmarkIndexALongRun(b *testing.B) {
	for _, n := range []int{10_000, 20_000, 40_000} {
		text := longRun(n)
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			for b.Loop() {
				Index(text)
			}
		})
	}
}

func TestPiecesAreFew(t *testing.T) {
	var long strings.Builder
	for i := range 200 {
		long.WriteRune(rune('一' + i))
	}
	if n := len(Pieces(long.String())); n != MaxPieces {
		t.Errorf("%d pieces, want %d", n, MaxPieces)
	}
}

// Wherever a long text is cut, each word standing in it is whole in a part.
func TestIndexPartsKeepWordsWhole(t *testing.T) {
	var b strings.Builder
	for i := range 900 {
		b.WriteRune(rune('一' + 7*i%20000))
		if i%5 == 0 {
			b.WriteString("é1")
		}
	}
	text := []rune(b.String())
	parts := IndexParts(b.String(), 3000)
	if len(parts) < 3 {
		t.Fatalf("%d parts", len(parts))
	}
	for _, p := range parts {
		if len(p) > 3000 {
			t.Errorf("a part has %d bytes", len(p))
		}
	}
	for from := range len(text) - MaxWordRunes {
		if text[from] < utf8.RuneSelf && from > 0 {
			continue // the 1 of é1 is inside a word of letters that stay together
		}
		for _, n := range []int{1, 3, MaxWordRunes} {
			w := string(text[from : from+n])
			if !slices.ContainsFunc(parts, func(p string) bool { return Has(p, w) }) {
				t.Fatalf("no part has %q, letters %d to %d", w, from, from+n)
			}
		}
	}
	if got := IndexParts(strings.Repeat("plan ", 9000), 3000); !slices.Equal(got, []string{"plan"}) {
		t.Errorf("a word said often fills %d parts", len(got))
	}
	if got := IndexParts(" %", 3000); got != nil {
		t.Errorf("nothing to index gives %q", got)
	}
}

func TestVietnameseTonePosition(t *testing.T) {
	for _, pair := range [][2]string{{"HÒA", "hoa\u0300"}, {"thủy", "THUY\u0309"}, {"khỏe", "khoẻ"}, {"ủy", "uỷ"}, {"hóa", "hoá"}, {"họa", "hoạ"}, {"hũy", "huỹ"}} {
		a, b := pair[0], pair[1]
		if !HasWords(a, Words(b)) || !HasWords(b, Words(a)) {
			t.Errorf("%s missed %s", a, b)
		}
	}
	if HasWords("hóa", Words("hoà")) || HasWords("hòa", Words("hoá")) || HasWords("poésie", Words("póe")) {
		t.Error("changed another tone or language")
	}
}
