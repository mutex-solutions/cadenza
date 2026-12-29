package mention

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// earlierExcerpt is how servers before 0.3.14 cut and kept the words.
func earlierExcerpt(text string, m Mention) string {
	left, right := max(0, m.Start-120), min(len(text), m.End+120)
	for !utf8.RuneStart(text[left]) {
		left++
	}
	for right < len(text) && !utf8.RuneStart(text[right]) {
		right--
	}
	return text[left:right]
}

const plan = "Kế hoạch ra mắt trang thanh toán mùa xuân cho cả nhóm xem trước khi chốt với khách hàng.\n\n" +
	"Nhờ chị @mai kiểm tra bảng giá trước thứ Sáu.\n\n## Lịch\n\n- Thứ Ba: **thử nghiệm** với nhóm nhỏ\n- Thứ Năm: ra mắt cho mọi khách hàng\n"

func TestQuoteReadsAsASentence(t *testing.T) {
	cases := []struct{ why, text, want string }{
		{"name first", "@mai please review", "@mai please review"},
		{"a heading and a list", "# Ghi chú giá\n\n- [ ] Nhờ @mai xem\n- xong", "Ghi chú giá Nhờ @mai xem xong"},
		{"no space before the closing mark", "Chị @mai xem lại giúp. \n", "Chị @mai xem lại giúp."},
		{"bold, code, struck and links", "**Ask** _@mai_ about `prices` ~~now~~ in [the *plan*](https://x.test/a_(b)) <br>", "Ask @mai about prices now in the plan"},
		{"a table row", "| Who | What |\n|---|:-:|\n| @mai | prices |", "Who What @mai prices"},
		{"signs that are characters", "snake_case, 2 * 3, C# and #12 for ~5 € \\*so\\*, @mai", "snake_case, 2 * 3, C# and #12 for ~5 € *so*, @mai"},
		{"an address", "See <https://x.test/a_b_c> @mai", "See https://x.test/a_b_c @mai"},
		{"her name with a _ and a longer name", "@mai_2.x and @mai.tran, _@mai_", "@mai_2.x and @mai.tran, @mai"},
	}
	for _, c := range cases {
		t.Run(c.why, func(t *testing.T) {
			m := lastMai(t, c.text)
			for how, kept := range map[string]string{"new": Excerpt(c.text, m), "earlier": earlierExcerpt(c.text, m)} {
				if got := Quote(kept, "mai"); got != c.want {
					t.Errorf("%s: got  %q\nwant %q", how, got, c.want)
				}
			}
		})
	}
}

func lastMai(t *testing.T, text string) Mention {
	t.Helper()
	all := Find(text)
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].Handle == "mai" {
			return all[i]
		}
	}
	t.Fatalf("no @mai in %q", text)
	return Mention{}
}

func TestQuoteCutsAtWords(t *testing.T) {
	m := lastMai(t, plan)
	words := " " + strings.Join(strings.Fields(strings.NewReplacer("#", "", "*", "", "- ", "").Replace(plan)), " ") + " "
	for how, kept := range map[string]string{"new": Excerpt(plan, m), "earlier": earlierExcerpt(plan, m)} {
		got := Quote(kept, "mai")
		inner := strings.TrimSuffix(strings.TrimPrefix(got, "…"), "…")
		if len(got) != len(inner)+2*len("…") || !strings.Contains(words, " "+inner+" ") {
			t.Errorf("%s: not whole words with … at both cuts: %q", how, got)
		}
		if len(kept) > len(earlierExcerpt(plan, m))+2 || strings.ContainsAny(got, "#*\n") {
			t.Errorf("%s: too much, or a sign: %q", how, got)
		}
	}
	// Without spaces between words, there is no better place to cut.
	chinese := strings.Repeat("价", 60) + " @mai"
	if got := Quote(Excerpt(chinese, lastMai(t, chinese)), "mai"); got != "…"+strings.Repeat("价", 38)+" @mai" {
		t.Errorf("chinese: %q", got)
	}
}

func FuzzQuote(f *testing.F) {
	f.Add(plan)
	f.Add("[a](b @mai [c")
	f.Fuzz(func(t *testing.T, text string) {
		if !utf8.ValidString(text) {
			return
		}
		for _, m := range Find(text) {
			kept := Excerpt(text, m)
			if len(kept) > len(earlierExcerpt(text, m)) && !strings.Contains(kept, "…") {
				t.Fatalf("keeps more than before: %q", kept)
			}
			got := Quote(kept, m.Handle)
			if !strings.Contains(got, "@"+m.Handle) || !utf8.ValidString(got) || strings.TrimSpace(got) != got {
				t.Fatalf("%q from %q", got, kept)
			}
		}
	})
}

func TestAnExcerptEndsAfterALetterWithItsMarks(t *testing.T) {
	letter := "か\u3099" // six bytes
	text := "@mai 見て" + strings.Repeat(letter, 40)
	if got := Excerpt(text, Mention{Start: 0, End: 4}); !strings.HasSuffix(got, letter+"…") {
		t.Errorf("kept %+q", got)
	}
}
