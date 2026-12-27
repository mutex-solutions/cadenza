package markdown

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func render(t *testing.T, in string) string {
	t.Helper()
	return New().Render(in)
}

func TestXSSVectors(t *testing.T) {
	cases := map[string]string{
		"script tag":        "<script>alert(1)</script>",
		"img onerror":       `<img src=x onerror=alert(1)>`,
		"inline html":       `hi <b onmouseover=alert(1)>x</b>`,
		"javascript link":   `[click](javascript:alert(1))`,
		"JaVaScRiPt link":   `[click](JaVaScRiPt:alert(1))`,
		"entity javascript": `[click](&#106;avascript:alert(1))`,
		"hex entity":        `[click](&#x6A;avascript&#58;alert(1))`,
		"autolink js":       `<javascript:alert(1)>`,
		"vbscript":          `[x](vbscript:msgbox(1))`,
		"data link":         `[x](data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==)`,
		"data image":        `![x](data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=)`,
		"js image":          `![x](javascript:alert(1))`,
		"file link":         `[x](file:///etc/passwd)`,
		"ref link js":       "[x][r]\n\n[r]: javascript:alert(1)",
		"tab in scheme":     "[x](java\tscript:alert(1))",
		"title break-out":   `[x](https://a.example "\" onclick=\"alert(1)")`,
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			out := strings.ToLower(render(t, in))
			for _, bad := range []string{
				"<script", `href="javascript`, `href="vbscript`, `href="data`, `href="file`,
				`src="javascript`, `src="data`, "onerror=", "onmouseover=", "<img src=x", `" onclick`,
			} {
				if strings.Contains(out, bad) {
					t.Fatalf("output contains %q:\n%s", bad, out)
				}
			}
		})
	}
}

func TestUnsafeLinkKeepsText(t *testing.T) {
	out := render(t, `[click me](javascript:alert(1))`)
	if !strings.Contains(out, "click me") || strings.Contains(out, "<a") {
		t.Fatalf("got %s", out)
	}
	out = render(t, `![the alt](data:image/png;base64,AAAA)`)
	if !strings.Contains(out, "the alt") || strings.Contains(out, "<img") {
		t.Fatalf("got %s", out)
	}
	out = render(t, `<javascript:alert(1)>`)
	if strings.Contains(out, "<a") {
		t.Fatalf("got %s", out)
	}
}

// A link into the app is drawn as its words only: under an agent's words
// it would open a screen of the app, such as a setting.
func TestLinksIntoTheAppAreRemoved(t *testing.T) {
	for _, dest := range []string{"/a/t_81", "/settings/sharing", "../library", "?page=plan", "settings", "./x#y"} {
		if out := render(t, "Tap [Approve]("+dest+") now"); strings.Contains(out, "<a") || !strings.Contains(out, "Approve") {
			t.Errorf("%s: %s", dest, out)
		}
	}
}

func TestLinkAttributes(t *testing.T) {
	cases := []struct {
		in, href string
		external bool
	}{
		{`[a](https://example.com/x)`, `href="https://example.com/x"`, true},
		{`[a](http://example.com)`, `href="http://example.com"`, true},
		{`[a](//example.com/p)`, `href="//example.com/p"`, true},
		{`<https://example.com>`, `href="https://example.com"`, true},
		{`see www.example.com now`, `href="http://www.example.com"`, true},
		{`[a](mailto:me@example.com)`, `href="mailto:me@example.com"`, false},
		{`mail me@example.com`, `href="mailto:me@example.com"`, false},
		{`[a](#section)`, `href="#section"`, false},
	}
	for _, c := range cases {
		out := render(t, c.in)
		if !strings.Contains(out, c.href) {
			t.Errorf("%s: want %s in %s", c.in, c.href, out)
		}
		hasAttrs := strings.Contains(out, `rel="noopener noreferrer nofollow"`) && strings.Contains(out, `target="_blank"`)
		if hasAttrs != c.external {
			t.Errorf("%s: external attrs = %v, want %v: %s", c.in, hasAttrs, c.external, out)
		}
	}
}

func TestSafeImage(t *testing.T) {
	out := render(t, `![cat](https://example.com/cat.webp)`)
	if !strings.Contains(out, `<img src="https://example.com/cat.webp" alt="cat"`) {
		t.Fatalf("got %s", out)
	}
}

func TestTable(t *testing.T) {
	out := render(t, "| a | b |\n|---|---|\n| 1 | 2 |\n")
	for _, want := range []string{"<table>", "<th>a</th>", "<td>2</td>"} {
		if !strings.Contains(out, want) {
			t.Fatalf("want %s in %s", want, out)
		}
	}
}

func TestTaskListAndStrikethrough(t *testing.T) {
	out := render(t, "- [x] done\n- [ ] todo\n\n~~old~~")
	if !strings.Contains(out, `checked="" disabled="" type="checkbox"`) {
		t.Fatalf("no checked box: %s", out)
	}
	if !strings.Contains(out, `<input disabled="" type="checkbox"`) {
		t.Fatalf("no open box: %s", out)
	}
	if !strings.Contains(out, "<del>old</del>") {
		t.Fatalf("no strikethrough: %s", out)
	}
}

func TestEscapesText(t *testing.T) {
	out := render(t, "a < b & \"c\"")
	if !strings.Contains(out, "a &lt; b &amp; &quot;c&quot;") {
		t.Fatalf("got %s", out)
	}
}

func TestTruncate(t *testing.T) {
	long := strings.Repeat("é", MaxInput+100)
	got := truncate(long, MaxInput)
	if n := len([]rune(got)); n != MaxInput {
		t.Fatalf("runes = %d", n)
	}
	if truncate("short", 10) != "short" {
		t.Fatal("short changed")
	}
	// Byte length over n but rune count under n.
	if s := strings.Repeat("é", 6); truncate(s, 8) != s {
		t.Fatal("multi-byte under limit changed")
	}
	out := render(t, strings.Repeat("a", MaxInput+500))
	if c := strings.Count(out, "a"); c != MaxInput {
		t.Fatalf("rendered %d chars", c)
	}
}

func TestClassify(t *testing.T) {
	if s, _ := classify("http://[::1"); s {
		t.Fatal("bad url accepted")
	}
	if s, _ := classify("a\x00b"); s {
		t.Fatal("control char accepted")
	}
}

// A canvas image that names one of its files points at that file; other
// images keep the usual rules, and plain Render changes nothing.
func TestRenderFilesPointsImagesAtAttachedFiles(t *testing.T) {
	r := New()
	files := map[string]string{"promo after.png": "ab12", "chart.png": "cd34"}
	md := "![after](promo%20after.png) ![c](./chart.png) ![x](other.png) ![bad](javascript:alert(1))"
	got := r.RenderFiles(md, files)
	for _, want := range []string{`src="cadenza-file:ab12"`, `src="cadenza-file:cd34"`, `src="other.png"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, `<img src="javascript`) {
		t.Errorf("unsafe image kept: %s", got)
	}
	if plain := r.Render(md); strings.Contains(plain, "cadenza-file:") {
		t.Errorf("Render rewrote images: %s", plain)
	}
}

// A wide header over many short rows stays text: filled up, 100,000
// characters of it would be gigabytes of HTML.
func TestHugeTableStaysText(t *testing.T) {
	const columns = 10_000
	src := strings.Repeat("a|", columns) + "\n" + strings.Repeat("-|", columns) + "\n" + strings.Repeat("b|\n", 20_000)
	if out := render(t, src); strings.Contains(out, "<table") || len(out) > 1<<20 {
		t.Fatalf("%d bytes of HTML", len(out))
	}
	// A large table with its cells written is still a table.
	row := strings.Repeat("a|", 100) + "\n"
	out := render(t, row+strings.Repeat("-|", 100)+"\n"+strings.Repeat(row, 400))
	if strings.Count(out, "<td>a</td>") != 40_000 {
		t.Fatal("a 40,000-cell table was not drawn")
	}
}

// Marks that close nothing are each compared with all before them, so past a
// limit they stay as typed; the rest of the text is drawn as ever.
func TestTooManyMarksStayText(t *testing.T) {
	bad := strings.Repeat("*a_ ", library.MaxCanvasBody/8)
	out := render(t, "# Title\n\n**bold** [x](https://a.example)\n\n|a_b|\n|-|\n|c|\n\n"+bad)
	for _, want := range []string{"<h1>Title</h1>", "**bold** <a href=", "<td>c</td>", "*a_ *a_"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in %.200s", want, out)
		}
	}
	// Marks spread over a long text are not too many: each block has few.
	out = render(t, strings.Repeat("**a** _b_ ~~c~~\n\n", 5_000))
	if strings.Count(out, "<strong>a</strong> <em>b</em> <del>c</del>") != 5_000 {
		t.Fatal("marks in a long text were not drawn")
	}
}

// The longest canvas the server takes renders to its last word.
func TestLongestCanvasIsNotCut(t *testing.T) {
	const end = "THE-END"
	body := strings.Repeat("chữ ", (library.MaxCanvasBody-len(end))/4) + end
	if out := render(t, body); !strings.Contains(out, end) {
		t.Fatalf("the end of a %d-character canvas is missing", library.MaxCanvasBody)
	}
}

// The Markdown still spells the old name after a copy cleans its files.
func TestImageWithOldFileName(t *testing.T) {
	got := New().RenderFiles(`![plan](plan%0A%E2%80%AE.png)`, map[string]string{"plan__.png": "ab12"})
	if !strings.Contains(got, `src="cadenza-file:ab12"`) {
		t.Errorf("lost image: %s", got)
	}
}
