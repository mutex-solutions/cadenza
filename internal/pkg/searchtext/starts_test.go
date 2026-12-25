package searchtext

import (
	"strings"
	"testing"
	"testing/quick"
)

// StartsWords says what the index of the text says, whatever the title: its
// short way for ASCII is never another answer.
func TestStartsWordsIsTheIndex(t *testing.T) {
	long := strings.Repeat("a", 10000)
	titles := []string{"", " ", "Fix checkout login", "fix_login2 v0.3.7", "Kế hoạch Đà Nẵng", "🚀 Launch 🎉 plan", "100% done_50%", "a\x00b\x1fc\x10d", "a\xffb",
		long, strings.Repeat("x", MaxWordRunes) + "yz end", strings.Repeat("字", 3000), "ＦＵＬＬ width", "İstanbul", "K elvin", "(draft)[2]", "日本語 テスト"}
	words := []string{"f", "fix", "login", "login2", "ogin", "ke", "kế", "da", "launch", "100", "50", "b", "c", "d", "0", "1", "p", "a", long[:MaxWordRunes],
		long[:MaxWordRunes+1], strings.Repeat("x", MaxWordRunes), strings.Repeat("x", MaxWordRunes) + "y", "字", "full", "i", "k", "kelvin", "elvin", "draft", "日本", "end", ""}
	check := func(title string, words ...string) {
		t.Helper()
		want := true
		for _, w := range words {
			want = want && strings.Contains(" "+Index(title), " "+w)
		}
		if got := StartsWords(title, words); got != want {
			t.Errorf("StartsWords(%.60q, %.60q) = %v, the index says %v", title, words, got, want)
		}
	}
	for _, title := range titles {
		check(title)
		for i, w := range words {
			check(title, w)
			check(title, w, words[(i+7)%len(words)])
		}
	}
	// Each byte picks a letter, so that words often meet.
	letters := []rune("aB1 _-%\x10\x00Kế😀")
	text := func(picks []byte) string {
		var b strings.Builder
		for _, p := range picks {
			b.WriteRune(letters[int(p)%len(letters)])
		}
		return b.String()
	}
	random := func(title []byte, words [2]byte) bool {
		check(text(title), Words(text(words[:]))...)
		return !t.Failed()
	}
	if err := quick.Check(random, &quick.Config{MaxCount: 20000}); err != nil {
		t.Error(err)
	}
}

// Most titles are plain, and a search asks this of every copy a person
// received: that makes no index.
func TestStartsWordsOfAPlainTitleAllocatesNothing(t *testing.T) {
	words := []string{"checkout", "log"}
	if n := testing.AllocsPerRun(100, func() { StartsWords("Fix the Checkout login (v2)", words) }); n != 0 {
		t.Errorf("%v allocations, want none", n)
	}
}
