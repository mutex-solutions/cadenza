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

// Lists inside each other stop at a depth nobody writes by hand; the marks
// past it stay as typed and the words are kept.
func TestListDepthStaysBounded(t *testing.T) {
	r := New()
	for _, mark := range []string{"- ", "* ", "+ ", "1. ", "-\t"} {
		tag, next := "<ul>", 1 // the list after the quote
		if mark == "1. " {
			tag, next = "<ol>", 0
		}
		for _, n := range []int{1, 32, 33, 200, (MaxInput - 20) / len(mark)} {
			got := r.Render("> " + strings.Repeat(mark, n) + "`note`\n\n- next")
			if lists := strings.Count(got, tag) - next; lists != min(n, 32) || !strings.Contains(got, "<code>note</code>") {
				t.Errorf("%q %d times: got %d lists inside each other, want %d, and the words kept", mark, n, lists, min(n, 32))
			}
		}
	}
	// A list of many items and the usual outline are as before.
	if got := r.Render(strings.Repeat("- a\n", 500)); strings.Count(got, "<li>") != 500 {
		t.Errorf("got %d of 500 items", strings.Count(got, "<li>"))
	}
	if got := r.Render("- a\n  - b\n    1. c\n       - [x] d\n"); strings.Count(got, "<ul>") != 3 || strings.Count(got, "<ol>") != 1 {
		t.Errorf("an outline of four levels changed: %s", got)
	}
}

func TestReferenceBatchesKeepMultilineTitlesAndProse(t *testing.T) {
	r := New()
	const body = `[link]: https://example.org/
 "the ]: in the title"

[link]`
	before := strings.Repeat("[a]: b\n", 255)
	if got, want := r.Render(before+body), r.Render(body); got != want {
		t.Errorf("at the batch boundary: %q, want %q", got, want)
	}
	prose := "first line\n" + strings.Repeat("[a]: b\n", 1000)
	if got := r.Render(prose); strings.Count(got, "[a]: b") != 1000 || strings.Count(got, "<p>") != 1 {
		t.Errorf("reference-like text split a paragraph: %.100s", got)
	}
}

// A reference repeats its address and title at every use. What that adds up
// to is bounded: past it the words stay without their link, and links with
// their own address, however many, all stay.
func TestRepeatedAddressesStayBounded(t *testing.T) {
	r := New()
	long := strings.Repeat("a", 45_000)
	for name, text := range map[string]string{
		"links":             "[a]: https://" + long + "\n\n" + strings.Repeat("[a] ", 13_000),
		"titles":            "[a]: https://b.c '" + long + "'\n\n" + strings.Repeat("[a] ", 13_000),
		"pictures":          "[a]: https://" + long + "\n\n" + strings.Repeat("![a] ", 10_000),
		"titles of a file":  "[a]: a.png '" + long + "'\n\n" + strings.Repeat("![a] ", 10_000),
		"escaped addresses": "[a]: https://b.c?" + strings.Repeat("&", 45_000) + "\n\n" + strings.Repeat("[a] ", 13_000),
	} {
		for kind, got := range map[string]string{"text": r.RenderFiles(text, map[string]string{"a.png": "0123"}), "note": r.RenderNote(text, nil)} {
			if len(got) > 4<<20 {
				t.Errorf("%s in a %s: %d bytes became %d", name, kind, len(text), len(got))
			}
			if n := strings.Count(got, "a "); n < 9_000 {
				t.Errorf("%s in a %s: %d of the words are left", name, kind, n)
			}
		}
	}
	const own = "[a](https://example.org/a/b/c) "
	if n := strings.Count(r.Render(strings.Repeat(own, MaxInput/len(own))), "<a "); n != MaxInput/len(own) {
		t.Errorf("%d links are left of a text of only links", n)
	}
	guide := "[a]: https://example.org/guide\n\n" + strings.Repeat("[a] ", 2_000)
	if n := strings.Count(r.Render(guide), "<a "); n != 2_000 {
		t.Errorf("%d of 2000 uses of an ordinary reference are links", n)
	}
}
