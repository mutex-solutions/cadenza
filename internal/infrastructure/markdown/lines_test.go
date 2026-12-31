package markdown

import (
	"encoding/json"
	"flag"
	"html"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit/pace"
)

var update = flag.Bool("update", false, "write testdata/note-lines.json again")

// typed are lines a person types; W is a word of the line's own.
var typed = []string{"W", "**W**", "- W", "- [ ] W", "- [x] W", "1. W", "2. W", "  - W", "  W", "> W", "> - W", "# W", "| W | x |",
	"```", "---", "![W](p.png)", "[W](https://a.example)", "`W`", ""}

// words puts a word of its own on each line.
func words(lines ...string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.ReplaceAll(l, "W", "w"+strconv.Itoa(i+1))
	}
	return strings.Join(out, "\n")
}

var (
	lineEnds  = regexp.MustCompile(`<br>\n?|</?(?:p|li|ul|ol|h[1-6]|blockquote|pre|tr|table|thead|tbody|hr)[ >]`)
	alts      = regexp.MustCompile(`<img [^>]*alt="([^"]*)"[^>]*>`)
	otherTags = regexp.MustCompile(`<[^>]*>`)
	wordForm  = regexp.MustCompile(`w\d`)
)

// readLines are the lines of the HTML with something on them, as a reader
// sees them: a line end in a paragraph is only a space, in code it is one.
func readLines(out string) []string {
	var b strings.Builder
	for i, part := range strings.Split(out, "<pre>") {
		code, rest, found := strings.Cut(part, "</pre>")
		if i == 0 || !found {
			code, rest = "", part
		}
		b.WriteString("\n" + code + "\n" + lineEnds.ReplaceAllString(strings.ReplaceAll(lineEnds.ReplaceAllString(rest, "\x00$0"), "\n", " "), "\n"))
	}
	var lines []string
	for l := range strings.SplitSeq(strings.ReplaceAll(b.String(), "\x00", "\n"), "\n") {
		l = html.UnescapeString(otherTags.ReplaceAllString(alts.ReplaceAllString(l, "$1"), ""))
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

// No two typed lines are read as one, and none is lost or moved, whatever
// three lines follow each other.
func TestEveryTypedLineOfANoteIsALineToRead(t *testing.T) {
	r, wrong, n := New(), 0, 0
	for _, a := range typed {
		for _, b := range typed {
			for _, c := range typed {
				text := words(a, b, c)
				var want, got []string
				for l := range strings.SplitSeq(text, "\n") {
					want = append(want, wordForm.FindAllString(l, -1)...)
				}
				out := r.RenderNote(text, nil)
				for _, l := range readLines(out) {
					if w := wordForm.FindAllString(l, -1); len(w) > 0 {
						got = append(got, strings.Join(w, " "))
					}
				}
				n++
				if strings.Join(got, "\n") != strings.Join(want, "\n") {
					if wrong++; wrong <= 10 {
						t.Errorf("%q is read as the lines %q\n%s", text, got, out)
					}
				}
			}
		}
	}
	if wrong > 0 {
		t.Errorf("%d of %d texts are read otherwise than typed", wrong, n)
	}
}

func TestNoteLines(t *testing.T) {
	const br = "<br>\n"
	for name, c := range map[string]struct{ in, want string }{
		"an address":                    {"Mutex Solutions\n12 Harbour Road\nDa Nang", "<p>Mutex Solutions" + br + "12 Harbour Road" + br + "Da Nang</p>\n"},
		"under a checklist":             {"- [ ] book\nAdded later", "<ul>\n<li><input disabled=\"\" type=\"checkbox\"> book</li>\n</ul>\n<p>Added later</p>\n"},
		"under an inner list":           {"- a\n  - b\nc", "<ul>\n<li>a\n<ul>\n<li>b</li>\n</ul>\n</li>\n</ul>\n<p>c</p>\n"},
		"indented under an item":        {"- a\n  b", "<ul>\n<li>a" + br + "b</li>\n</ul>\n"},
		"under a quote":                 {"> a\nb", "<blockquote>\n<p>a</p>\n</blockquote>\n<p>b</p>\n"},
		"two lines of a quote":          {"> a\n> b", "<blockquote>\n<p>a" + br + "b</p>\n</blockquote>\n"},
		"the numbers go on":             {"1. a\nb\n2. c", "<ol>\n<li>a</li>\n</ol>\n<p>b</p>\n<ol start=\"2\">\n<li>c</li>\n</ol>\n"},
		"a year starts no list":         {"in\n1986. It", "<p>in" + br + "1986. It</p>\n"},
		"a year under a list is none":   {"- a\nin\n1986. It", "<ul>\n<li>a</li>\n</ul>\n<p>in" + br + "1986. It</p>\n"},
		"a rule after a list":           {"- a\nb\n---", "<ul>\n<li>a</li>\n</ul>\n<p>b</p>\n<hr>\n"},
		"a heading by its line":         {"a\n===\nb", "<h1>a</h1>\n<p>b</p>\n"},
		"a link over two lines":         {"[a\nb](https://x.example)", `<p><a href="https://x.example" rel="noopener noreferrer nofollow" target="_blank">a` + br + "b</a></p>\n"},
		"bold over two lines":           {"**a\nb**", "<p><strong>a" + br + "b</strong></p>\n"},
		"backticks two lines apart":     {"`a\nb`", "<p><code>a" + br + "b</code></p>\n"},
		"a description over two lines":  {"![a\nb](x.png)", "<p><img src=\"x.png\" alt=\"a b\"></p>\n"},
		"Markdown's own break is one":   {"a  \nb\\\nc", "<p>a" + br + "b" + br + "c</p>\n"},
		"Windows line ends":             {"a\r\nb\r\n- c\r\nd", "<p>a" + br + "b</p>\n<ul>\n<li>c</li>\n</ul>\n<p>d</p>\n"},
		"code":                          {"```\na\n\nb\n```\nc", "<pre><code>a\n\nb\n</code></pre>\n<p>c</p>\n"},
		"a definition is still no line": {"[r]: https://x.example\n[r]", `<p><a href="https://x.example" rel="noopener noreferrer nofollow" target="_blank">r</a>` + "</p>\n"},
	} {
		if got := New().RenderNote(c.in, nil); got != c.want {
			t.Errorf("%s: %q is\n%s\nwant\n%s", name, c.in, got, c.want)
		}
	}
	table := "| a | b |\n|---|---|\n| 1 | 2 |"
	if got, want := New().RenderNote(table, nil), New().Render(table); got != want {
		t.Errorf("a table in a note is\n%s\nwant\n%s", got, want)
	}
	if got := New().RenderNote("![a](x.png)\nb", map[string]string{"x.png": "aaa"}); got != "<p><img src=\"cadenza-file:aaa\" alt=\"a\">"+br+"b</p>\n" {
		t.Errorf("an attached picture is %s", got)
	}
}

// What agents post keeps Markdown's own rule, to the byte.
func TestAgentsMarkdownKeepsItsLines(t *testing.T) {
	in := "one\ntwo\n\n- a\nb\n\n> q\nr\n\n`c\nd`\n\n![e\nf](x.png)"
	want := "<p>one\ntwo</p>\n<ul>\n<li>a\nb</li>\n</ul>\n<blockquote>\n<p>q\nr</p>\n</blockquote>\n<p><code>c d</code></p>\n<p><img src=\"x.png\" alt=\"e\nf\"></p>\n"
	if got := New().Render(in); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if got := New().RenderFiles(in, map[string]string{"y.png": "aaa"}); got != want {
		t.Errorf("with files: got\n%s\nwant\n%s", got, want)
	}
}

// testdata/note-lines.json is what the editor's tests compare its lines with
// (client/packages/note-editor/src/read.test.ts).
func TestNoteLinesFile(t *testing.T) {
	type sample struct {
		Text string `json:"text"`
		HTML string `json:"html"`
	}
	texts := []string{"Mutex Solutions\n12 Harbour Road\nDa Nang", "- [ ] book the room\nAdded later: tell the press.",
		"Tên\n\tđịa chỉ\nsố 12", "a *b\nc* d", "say `x\nand `y", "a\r\nb", "1. a\nb\n2. c\nd", "> a\n> b\nc\n> d", "- a\n  - b\n    c\nd\n- e",
		"| a | b |\n|---|---|\n| 1 | 2 |\n\nc\nd", "```js\na\n\n  b\n```\nc\nd", "a  \nb\\\nc", "# a\nb\n## c\nd", "5 < 6 & 7 > 6\n\"q\""}
	for _, a := range typed {
		for _, b := range typed {
			texts = append(texts, words(a, b))
		}
	}
	r := New()
	var b strings.Builder
	for i, text := range texts {
		line := &strings.Builder{}
		enc := json.NewEncoder(line)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(sample{Text: text, HTML: r.RenderNote(text, nil)}); err != nil {
			t.Fatal(err)
		}
		b.WriteString(map[bool]string{true: "[\n", false: ",\n"}[i == 0] + strings.TrimSpace(line.String()))
	}
	b.WriteString("\n]\n")
	const name = "testdata/note-lines.json"
	if *update {
		if err := os.MkdirAll("testdata", 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if stored, err := os.ReadFile(name); err != nil || string(stored) != b.String() {
		t.Fatalf("%s is old (%v): run go test ./internal/infrastructure/markdown -run TestNoteLinesFile -update", name, err)
	}
}

// Many lines at the margin cost no more than in proportion.
func TestCostlyNotesRenderInProportion(t *testing.T) {
	r := New()
	for name, piece := range map[string]string{"lines": "a\n", "under items": "- a\nb\n", "under quotes": "> a\nb\n", "numbers": "1. a\nb\n",
		"deep": strings.Repeat("> ", 40) + "a\nb\n", "ticks": "`a\n", "pictures": "![a\n", "rules": "- a\nb\n---\n"} {
		inProportion(t, name, func(n int) string { return strings.Repeat(piece, n/len(piece)) }, func(text string) {
			if out := r.RenderNote(text, nil); len(out) > 24*len(text) {
				t.Fatalf("%s: %d bytes became %d", name, len(text), len(out))
			}
		})
	}
}

// inProportion checks that the longest text costs at most twice as much for
// each character as a sixteenth of it.
func inProportion(t *testing.T, name string, text func(n int) string, render func(string)) {
	t.Helper()
	const parts, limit = 16, 2
	short, long := text(MaxInput/parts), text(MaxInput)
	if g := pace.SerialGrowth(3, parts, limit, func() { render(short) }, func() { render(long) }); g > limit {
		t.Errorf("%s: a character of the longest text costs %.1f times one of a text %d times shorter", name, g, parts)
	}
}

func BenchmarkRender(b *testing.B) {
	note := strings.Repeat("Mutex Solutions\n12 Harbour Road\n\n- [ ] book the **room**\nAdded later: tell [the press](https://a.example).\n\n", 20)
	r, plain := New(), strings.Repeat("Mutex Solutions has **an office** in Da Nang.\n\n", 80)
	b.Run("plain-agents", func(b *testing.B) {
		for b.Loop() {
			r.Render(plain)
		}
	})
	b.Run("plain-note", func(b *testing.B) {
		for b.Loop() {
			r.RenderNote(plain, nil)
		}
	})
	b.Run("agents", func(b *testing.B) {
		b.SetBytes(int64(len(note)))
		for b.Loop() {
			r.Render(note)
		}
	})
	b.Run("note", func(b *testing.B) {
		b.SetBytes(int64(len(note)))
		for b.Loop() {
			r.RenderNote(note, nil)
		}
	})
}
