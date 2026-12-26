package markdown

import (
	"strings"
	"testing"
)

func TestQuoteDepthAndLinkWorkStayBounded(t *testing.T) {
	r := New()
	for _, n := range []int{1, 32, 33, 200} {
		got := r.Render("- " + strings.Repeat("> ", n) + "**note**\n\n> next")
		if strings.Count(got, "<blockquote>") != min(n, 32)+1 || !strings.Contains(got, "<strong>note</strong>") {
			t.Errorf("%d levels: got %d quotes including the next paragraph", n, strings.Count(got, "<blockquote>"))
		}
	}
	const link = "[ok](https://example.org)"
	got := r.Render(strings.Repeat("[a]( ", 1001) + link + "\n\n" + link)
	if n := strings.Count(got, ">ok</a>"); n != 1 {
		t.Errorf("expected only the fresh paragraph's link, got %d links", n)
	}
	if got := r.Render(strings.Repeat(link+" ", 1100)); strings.Count(got, ">ok</a>") != 1100 {
		t.Error("complete links should not use up the allowance for unfinished links")
	}
}
