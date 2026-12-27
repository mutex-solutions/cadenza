package cadenzafile

import (
	"html/template"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
)

func TestPageWrapsLongTitles(t *testing.T) {
	title := strings.Repeat("A", 145)
	b, err := Page(Manifest{Artifact: Artifact{Title: title}}, Content{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "<h1>"+title+"</h1>") || !strings.Contains(string(b), "overflow-wrap:anywhere") {
		t.Fatal("readable page must wrap the complete title")
	}
}

// A long word in the text, a file's name or the sender's wraps as the title does.
func TestPageWrapsLongWordsEverywhere(t *testing.T) {
	b, err := Page(Manifest{}, Content{Body: strings.Repeat("A", 145)})
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`body\{[^}]*overflow-wrap:anywhere`).Match(b) {
		t.Fatalf("the whole page must wrap long words: %s", b)
	}
}

// The page opens from the reader's disk: no name or text in it becomes HTML.
func TestPageEscapesEveryField(t *testing.T) {
	const hostile = `"'><script>alert(1)</script>`
	f := media.FileRef{SHA256: hostile, Name: hostile, Size: 1}
	b, err := Page(Manifest{Sender: Sender{Name: hostile, Key: hostile}, Artifact: Artifact{Title: hostile, Files: []media.FileRef{f}}},
		Content{Body: hostile, Text: hostile})
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	if strings.Contains(page, "<script") || strings.Contains(page, `"'>`) {
		t.Errorf("a field reached the page as HTML: %s", page)
	}
	if n := strings.Count(page, "&lt;script&gt;alert(1)"); n < 7 {
		t.Errorf("%d of the 7 fields shown as text: %s", n, page)
	}
}

// testdata/page.html is the page as an html/template, which picks the
// escaping of every value by itself. Page must give the same bytes for any
// file. To change the page, change both.
var reference = template.Must(template.New("page").Parse(func() string {
	b, err := os.ReadFile("testdata/page.html")
	if err != nil {
		panic(err)
	}
	return string(b)
}()))

func referencePage(t testing.TB, m Manifest, c Content) string {
	t.Helper()
	type file struct{ SHA256, Name, Size string }
	var files []file
	for _, f := range m.Artifact.kept() {
		files = append(files, file{f.SHA256, f.Name, media.HumanSize(f.Size)})
	}
	var b strings.Builder
	err := reference.Execute(&b, map[string]any{
		"Lang": m.Artifact.Lang, "Title": m.Artifact.Title, "Version": m.Artifact.Version, "Sender": m.Sender.Name, "Fingerprint": m.Sender.Fingerprint(),
		"When": time.UnixMilli(m.CreatedAt).UTC().Format("2 Jan 2006"), "Body": c.Body, "Text": c.Text, "Files": files,
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func comparePages(t *testing.T, s string, when int64) {
	t.Helper()
	files := []media.FileRef{{SHA256: s, Name: s, Size: when}, {SHA256: "0f" + s, Name: s + ".png", Size: 1 << 20}}
	sender := Sender{Name: s, Key: s}
	cases := map[string]struct {
		m Manifest
		c Content
	}{
		"empty":       {},
		"text only":   {Manifest{Sender: sender, CreatedAt: when, Artifact: Artifact{Title: s, Version: 1}}, Content{Body: s}},
		"filled only": {Manifest{Sender: sender, CreatedAt: when, Artifact: Artifact{Title: s, Version: -3}}, Content{Text: s}},
		"files only":  {Manifest{Sender: sender, CreatedAt: when, Artifact: Artifact{Title: s, Version: 40, Files: files[:1]}}, Content{}},
		"everything":  {Manifest{Sender: sender, CreatedAt: when, Artifact: Artifact{Title: s, Lang: s, Version: 2, Files: files}}, Content{Body: s, Text: s + s}},
	}
	for name, c := range cases {
		got, err := Page(c.m, c.c)
		if err != nil {
			t.Fatal(err)
		}
		if want := referencePage(t, c.m, c.c); string(got) != want {
			t.Errorf("%s page with %q differs from the template.\n got: %s\nwant: %s", name, s, got, want)
		}
	}
}

// nasty are texts that each escaping rule treats differently.
var nasty = []string{
	"", "Plan", `"'><script>alert(1)</script>`, "a+b & c < d > e", "nul\x00byte", "bad utf8 \xff\xfe end", "línea ‑ 日本語 🎼",
	"javascript:alert(1)", "../../etc/passwd", "a b(c)'d\"", "%41%zz%", "100%", "back\\slash", "tab\there\r\n", "\u2028",
	"<!-- c -->", "</pre></style>", "{{.Title}}", "?q=1&r=2#f", "0f3a",
}

func TestPageMatchesTheTemplate(t *testing.T) {
	for _, s := range nasty {
		comparePages(t, s, 1766620800000)
	}
	for c := range 256 {
		comparePages(t, "a"+string([]byte{byte(c)})+"1", int64(c)<<40)
		comparePages(t, "%"+string([]byte{byte(c)}), -int64(c)<<44)
	}
}

func FuzzPageMatchesTheTemplate(f *testing.F) {
	for _, s := range nasty {
		f.Add(s, int64(0))
	}
	f.Fuzz(func(t *testing.T, s string, when int64) { comparePages(t, s, when) })
}

func TestArtifactLanguage(t *testing.T) {
	m := Manifest{Artifact: Artifact{Lang: "vi", Title: "Chào", Files: []media.FileRef{{Name: "plan.html"}}}}
	b, err := Page(m, Content{Body: "Xin chào"})
	if err != nil || !strings.Contains(string(b), `<div lang="vi"><pre>Xin chào`) {
		t.Fatal("missing language on exported body")
	}
	for _, want := range []string{`<h1 lang="vi">Chào</h1>`, `<h2 lang="en">Files</h2>`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("missing %s", want)
		}
	}
}
