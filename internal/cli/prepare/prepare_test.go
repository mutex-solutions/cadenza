package prepare

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
)

func TestMissingFile(t *testing.T) {
	_, err := File(context.Background(), "/nonexistent/x.png", Options{})
	if !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}

func TestFolderRefused(t *testing.T) {
	_, err := File(context.Background(), t.TempDir(), Options{})
	e := wantInvalid(t, err)
	if !strings.HasPrefix(e.Fix, "make it one file") {
		t.Fatalf("fix = %q", e.Fix)
	}
}

func TestEmptyFileRefused(t *testing.T) {
	_, err := File(context.Background(), writeFile(t, "a.pdf", nil), Options{})
	requireInvalid(t, err)
}

func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := File(ctx, writeFile(t, "a.pdf", []byte("%PDF-1.7")), Options{}); err == nil {
		t.Fatal("want error for cancelled context")
	}
}

func TestSecretFileRefused(t *testing.T) {
	_, err := File(context.Background(), writeFile(t, ".env", []byte("A=1")), Options{})
	requireInvalid(t, err)
}

func TestPDFPassThrough(t *testing.T) {
	path := writeFile(t, "report.pdf", []byte("%PDF-1.7 hello"))
	p, err := File(context.Background(), path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != media.SourcePDF || p.File.Type != media.TypePDF || p.Path != path || p.Data != nil || p.File.Name != "report.pdf" {
		t.Fatalf("got %+v", p)
	}
	checkRef(t, p)
	if p.Cleanup() != nil {
		t.Fatal("cleanup of pass-through must be a no-op")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("cleanup removed the original file")
	}
}

func TestPDFLimit(t *testing.T) {
	path := writeFile(t, "report.pdf", []byte("%PDF-1.7 hello world"))
	_, err := File(context.Background(), path, Options{Limits: Limits{PDFBytes: 5}})
	requireInvalid(t, err)
}

func TestOtherPassThrough(t *testing.T) {
	path := writeFile(t, "data.bin", []byte{1, 2, 3})
	p, err := File(context.Background(), path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != media.SourceOther || p.File.Type != media.TypeOctetStream {
		t.Fatalf("got %+v", p)
	}
	checkRef(t, p)
	_, err = File(context.Background(), path, Options{Limits: Limits{OtherBytes: 2}})
	requireInvalid(t, err)
}

// A text file is uploaded as it is, so secret-looking text in it is warned
// about, not hidden.
func TestTextFilesWarnAboutSecrets(t *testing.T) {
	line := "token used: ghp_" + strings.Repeat("Ab1", 12) + "\n"
	for _, name := range []string{"app.log", "data.csv", "conf.json", "conf.yaml", "main.py", "LICENSE"} {
		p, err := File(context.Background(), writeFile(t, name, []byte(line)), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Warnings) != 1 || !strings.HasPrefix(p.Warnings[0], name+": found 1 secret-looking value(s) (github-token)") {
			t.Errorf("%s: warnings %q", name, p.Warnings)
		}
		if string(checkRef(t, p)) != line {
			t.Errorf("%s: the bytes changed", name)
		}
	}
	for name, content := range map[string]string{"clean.log": "all fine\n", "nul.bin": "\x00" + line, "latin.bin": "\xff" + line} {
		p, err := File(context.Background(), writeFile(t, name, []byte(content)), Options{})
		if err != nil || len(p.Warnings) != 0 {
			t.Errorf("%s: %v, warnings %q", name, err, p.Warnings)
		}
	}
	long := writeFile(t, "long.log", []byte("a line\n"+line))
	p, err := File(context.Background(), long, Options{Limits: Limits{ScanBytes: 7}})
	if err != nil || len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "only the first") {
		t.Errorf("over the scan limit: %v, warnings %q", err, p.Warnings)
	}
}

func TestInlineSources(t *testing.T) {
	cases := map[string]media.Source{"flow.mmd": media.SourceMermaid, "chart.vl.json": media.SourceVega, "notes.md": media.SourceText}
	for name, src := range cases {
		p, err := File(context.Background(), writeFile(t, name, []byte("graph TD; a-->b")), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if !p.Inline || p.Source != src || p.Text != "graph TD; a-->b" || p.File != (media.FileRef{}) {
			t.Fatalf("%s: got %+v", name, p)
		}
		if _, err := p.Open(); err == nil {
			t.Fatalf("%s: Open must fail for inline text", name)
		}
	}
}

func TestPlainTextKeepsItsLines(t *testing.T) {
	long := strings.Repeat("a\n", template.MaxTextChars/2-1) + "a"
	for _, c := range []struct{ name, in, want string }{
		{"notes.txt", "Meeting notes\nBuy paint\n\nCall back\n", "Meeting notes  \nBuy paint\n\nCall back\n"},
		{"NOTES.TXT", "one  \r\ntwo\r\n", "one  \ntwo\n"},
		{"notes.md", "one\ntwo\n", "one\ntwo\n"},
		{"long.txt", long, long},
	} {
		p, err := File(context.Background(), writeFile(t, c.name, []byte(c.in)), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if p.Text != c.want {
			t.Errorf("%s: got %q, want %q", c.name, p.Text, c.want)
		}
	}
}

func TestInlineRedactsAndLimits(t *testing.T) {
	key := "AKIA" + "ABCDEFGHIJKLMNOP"
	path := writeFile(t, "notes.md", []byte("key "+key+" here"))
	p, err := File(context.Background(), path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p.Text, key) || !strings.Contains(p.Text, "[redacted aws-access-key]") || len(p.Warnings) != 1 {
		t.Fatalf("got %+v", p)
	}
	_, err = File(context.Background(), path, Options{Limits: Limits{InlineBytes: 3}})
	requireInvalid(t, err)
}

func TestReplaceExt(t *testing.T) {
	if replaceExt("/a/b/shot.final.png", ".webp") != "shot.final.webp" || replaceExt("x", ".mp4") != "x.mp4" {
		t.Fatal("replaceExt wrong")
	}
}
