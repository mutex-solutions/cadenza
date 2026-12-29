package markdown

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/testkit/pace"
)

// Texts made to cost a renderer much, each as long as the longest canvas, are
// rendered to a size that stays in proportion: an honest text of links grows
// about elevenfold.
func TestCostlyTextsRenderInProportion(t *testing.T) {
	n := MaxInput
	grow := func(piece func(i int) string) string {
		var b strings.Builder
		for i := 1; b.Len() < n; i++ {
			b.WriteString(piece(i))
		}
		return b.String()[:n]
	}
	cases := map[string]string{
		"quotes":        strings.Repeat(">", n),
		"quote lines":   strings.Repeat("> > > > > > > > > >\n", n/20),
		"brackets":      strings.Repeat("[", n),
		"bracket pairs": strings.Repeat("[a](", n/4),
		"closing":       strings.Repeat("]", n/2) + strings.Repeat("[", n/2),
		"pictures":      strings.Repeat("![", n/2),
		"backticks":     strings.Repeat("`a", n/2),
		"growing ticks": grow(func(i int) string { return strings.Repeat("`", i) + " " }),
		"lists":         strings.Repeat("- ", n/2),
		"nested list":   grow(func(i int) string { return strings.Repeat(" ", i*2) + "- a\n" }),
		"links":         strings.Repeat("http://a.b/ ", n/12),
		"angles":        strings.Repeat("<", n),
		"tags":          strings.Repeat("<a ", n/3),
		"entities":      strings.Repeat("&a", n/2),
		"references":    strings.Repeat("[a]: b\n", n/7),
		"reference use": "[a]: b\n" + strings.Repeat("[a]", n/3-3),
		"tasks":         strings.Repeat("- [ ] a\n", n/8),
		"headings":      strings.Repeat("#", n),
		"underlines":    strings.Repeat("a\n=\n", n/4),
		"emails":        strings.Repeat("a@b.c ", n/6),
		"www":           strings.Repeat("www.a.b(", n/8),
		"backslashes":   strings.Repeat("\\", n),
		"fences":        strings.Repeat("```\n", n/4),
		"tabs":          strings.Repeat("\t", n),
		"marks":         strings.Repeat("ก็", n/2),
		"one long row":  "|a|\n|-|\n" + strings.Repeat("|", n-10),
	}
	r := New()
	for name, text := range cases {
		out := r.Render(text)
		if len(out) > 12*len(text) {
			t.Errorf("%s: %d bytes became %d, with %d quotes inside each other", name, len(text), len(out), strings.Count(out, "<blockquote>"))
		}
	}
}

// The longest text takes about as long to render as four of a quarter of it, not
// four times as long.
func TestRenderTimeGrowsWithTheText(t *testing.T) {
	const parts = 4
	r := New()
	took := func(text string, times int) time.Duration {
		start := time.Now()
		for range times {
			r.Render(text)
		}
		return time.Since(start)
	}
	for name, piece := range map[string]string{"quotes": ">", "quotes with spaces": "> ", "opened links": "[a](", "lists": "- ", "numbered lists": "1. "} {
		// The last letter makes the marks before it a list, not a line.
		text := func(n int) string { return strings.Repeat(piece, n/len(piece)-1) + "a" }
		short, long := time.Hour, time.Hour
		for range 15 { // in turns: a slow moment meets both
			short, long = min(short, took(text(MaxInput/parts), parts)), min(long, took(text(MaxInput), 1))
		}
		t.Logf("%s: %.2f", name, float64(long)/float64(short))
		if long > 3*short { // what grows with the square takes four times as long
			t.Errorf("%s: %v for %d quarters of the longest text, %v for it whole", name, short, parts, long)
		}
	}
}

func TestRepeatedLinkDefinitionsStayBounded(t *testing.T) {
	r := New()
	text := "[a]: https://example.org/first\n" + strings.Repeat("[a]: b\n", 14000) + "[last]: https://example.org/last\n\n[a] and [last]"
	best := time.Hour
	for range 3 {
		start := time.Now()
		got := r.Render(text)
		best = min(best, time.Since(start))
		if !strings.Contains(got, `href="https://example.org/first"`) || !strings.Contains(got, `href="https://example.org/last"`) || len(got) > 300 {
			t.Fatalf("lost the first definition or the last link: %.300s", got)
		}
	}
	t.Logf("14000 repeated definitions: %v", best.Round(time.Millisecond))
	if limit := pace.Within(100 * time.Millisecond); best > limit {
		t.Errorf("14000 repeated definitions took %v, want at most %v", best.Round(time.Millisecond), limit)
	}
}

// A link's address can stand once in the text and be used by name many times.
// What those uses write is bounded by the text's length; past that the words
// stay without their link, and a picture becomes its description.
func TestAnAddressUsedManyTimesRendersInProportion(t *testing.T) {
	r := New()
	for name, text := range map[string]string{
		"links":    "[a]: https://a.b/" + strings.Repeat("c", 45_000) + "\n\n" + strings.Repeat("[a] ", 13_000),
		"titles":   "[a]: https://a.b/ '" + strings.Repeat("c", 45_000) + "'\n\n" + strings.Repeat("[a] ", 13_000),
		"pictures": "[a]: https://a.b/" + strings.Repeat("c", 45_000) + "\n\n" + strings.Repeat("![a] ", 10_000),
	} {
		for how, out := range map[string]string{"read": r.Render(text), "note": r.RenderNote(text, nil)} {
			if len(out) > 12*len(text) || !strings.Contains(out, "https://a.b/") || !strings.HasSuffix(out, " a</p>\n") {
				t.Errorf("%s, %s: %d bytes became %d, ending in %q", name, how, len(text), len(out), out[max(0, len(out)-20):])
			}
		}
	}
	// An ordinary text that names one long address often keeps every link.
	text := "[plan]: https://example.org/" + strings.Repeat("p", 300) + "\n\n" + strings.Repeat("See the [plan] for what comes next.\n\n", 40)
	if n := strings.Count(r.Render(text), "<a href="); n != 40 {
		t.Errorf("%d of 40 links are left", n)
	}
}
