package prepare

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"strings"
	"testing"
	"unicode/utf16"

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

// inUTF16 is text as a UTF-16 file with its byte order mark, little and big
// endian.
func inUTF16(text string) (le, be []byte) {
	for _, u := range utf16.Encode([]rune("\ufeff" + text)) {
		le, be = binary.LittleEndian.AppendUint16(le, u), binary.BigEndian.AppendUint16(be, u)
	}
	return le, be
}

// A text file saved as UTF-16, as Windows tools write logs, is checked too,
// in either byte order, and so is one cut inside a character at the limit.
func TestTextFilesInOtherEncodingsWarnAboutSecrets(t *testing.T) {
	line := "token used: ghp_" + strings.Repeat("Ab1", 12) + " ✓\n"
	le, be := inUTF16(line)
	for name, content := range map[string][]byte{"le.log": le, "be.log": be} {
		p, err := File(context.Background(), writeFile(t, name, content), Options{})
		if err != nil || len(p.Warnings) != 1 || !strings.HasPrefix(p.Warnings[0], name+": found 1 secret-looking value(s) (github-token)") {
			t.Errorf("%s: %v, warnings %q", name, err, p.Warnings)
		}
		if p != nil && !bytes.Equal(checkRef(t, p), content) {
			t.Errorf("%s: the bytes changed", name)
		}
	}
	cut := int64(strings.Index(line, "✓") + 1)
	p, err := File(context.Background(), writeFile(t, "cut.log", []byte(line)), Options{Limits: Limits{ScanBytes: cut}})
	if err != nil || len(p.Warnings) != 2 || !strings.Contains(p.Warnings[1], "found 1 secret-looking value(s)") {
		t.Fatalf("cut inside a character: %v, warnings %q", err, p.Warnings)
	}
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
	// A log in an old Windows encoding is text too.
	p, err := File(context.Background(), writeFile(t, "latin.log", []byte("caf\xe9\n"+line)), Options{})
	if err != nil || len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "found 1 secret-looking value(s) (github-token)") {
		t.Errorf("latin.log: %v, warnings %q", err, p.Warnings)
	}
	for name, content := range map[string]string{"clean.log": "all fine\n", "nul.bin": "\x00" + line, "data.bin": "\xff\x01" + line} {
		p, err := File(context.Background(), writeFile(t, name, []byte(content)), Options{})
		if err != nil || len(p.Warnings) != 0 {
			t.Errorf("%s: %v, warnings %q", name, err, p.Warnings)
		}
	}
	long := writeFile(t, "long.log", []byte("a line\n"+line))
	p, err = File(context.Background(), long, Options{Limits: Limits{ScanBytes: 7}})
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

// A web page saved as UTF-16 goes up as UTF-8, which is what the viewer
// reads, with its secrets hidden and its local files refused as in any page.
func TestAPageInUTF16IsReadAsAPage(t *testing.T) {
	token := "ghp_" + strings.Repeat("Ab1", 12)
	upload := func(content []byte) (string, []string) {
		t.Helper()
		p, err := File(context.Background(), writeFile(t, "report.html", content), Options{})
		if err != nil {
			t.Fatal(err)
		}
		return string(checkRef(t, p)), p.Warnings
	}
	le, be := inUTF16("<!doctype html><p>Café, token " + token + "</p>")
	for order, content := range map[string][]byte{"little endian": le, "big endian": be} {
		if got, warnings := upload(content); got != "<!doctype html><p>Café, token [redacted github-token]</p>" || len(warnings) != 1 {
			t.Errorf("%s: uploaded %q, warnings %q", order, got, warnings)
		}
	}
	clean, _ := inUTF16("<!doctype html><p>Café</p>")
	if got, warnings := upload(clean); got != "<!doctype html><p>Café</p>" || len(warnings) != 0 {
		t.Errorf("without a secret: uploaded %q, warnings %q", got, warnings)
	}
	local, _ := inUTF16(`<img src="shot.png">`)
	_, err := File(context.Background(), writeFile(t, "local.html", local), Options{})
	requireInvalid(t, err)
	// Two bytes a character in UTF-16, three in UTF-8: the limit is for what is uploaded.
	grows, _ := inUTF16(strings.Repeat("\u4e2d", 20))
	_, err = File(context.Background(), writeFile(t, "grows.html", grows), Options{Limits: Limits{PageBytes: 50}})
	requireInvalid(t, err)
}

// A note or diagram saved as UTF-16 keeps its words, with secrets hidden.
func TestInlineTextInUTF16KeepsItsWords(t *testing.T) {
	le, be := inUTF16("Café\nkey AKIA" + "ABCDEFGHIJKLMNOP")
	for name, want := range map[string]string{
		"notes.txt": "Café  \nkey [redacted aws-access-key]",
		"notes.md":  "Café\nkey [redacted aws-access-key]",
		"flow.mmd":  "Café\nkey [redacted aws-access-key]",
	} {
		for order, content := range map[string][]byte{"little endian": le, "big endian": be} {
			p, err := File(context.Background(), writeFile(t, name, content), Options{})
			if err != nil {
				t.Fatal(err)
			}
			if p.Text != want || len(p.Warnings) != 1 {
				t.Errorf("%s, %s: got %q, warnings %q", name, order, p.Text, p.Warnings)
			}
		}
	}
}

// A private key is refused in UTF-16 as it is in UTF-8.
func TestAPrivateKeyInUTF16IsRefused(t *testing.T) {
	le, be := inUTF16("-----BEGIN RSA PRIVATE KEY" + "-----\nMIIE\n")
	withZero, _ := inUTF16("\x00-----BEGIN RSA PRIVATE KEY" + "-----\nMIIE\n")
	for _, content := range [][]byte{le, be, withZero} {
		_, err := File(context.Background(), writeFile(t, "deploy.log", content), Options{})
		requireInvalid(t, err)
	}
}

// A log in UTF-32, or in UTF-16 with hardly any English in it and no byte order
// mark, is checked like any other, and a private key in it is refused.
func TestWideLogsAreChecked(t *testing.T) {
	utf32 := func(text string) []byte {
		b, _ := binary.Append(nil, binary.LittleEndian, []rune(text)) // runes have a fixed size
		return b
	}
	chinese := strings.Repeat("服务器日志记录了所有请求和回答的内容", 40) + "\n"
	token := "token used: ghp_" + strings.Repeat("Ab1", 12) + "\n"
	bare, _ := inUTF16(chinese + token)
	long, _ := inUTF16(strings.Repeat(chinese[:len(chinese)-1], 100) + token)
	bothWays, _ := inUTF16(strings.Repeat("\u4e00", 200) + token)
	for name, content := range map[string][]byte{"mark.log": utf32("\ufeff" + token), "no-mark.log": utf32(token), "chinese.log": bare[2:],
		"long.log": long[2:], "both-ways.log": bothWays[2:]} {
		p, err := File(context.Background(), writeFile(t, name, content), Options{})
		if err != nil || len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "(github-token)") {
			t.Errorf("%s: %v, %+v", name, err, p)
		}
	}
	key := "-----BEGIN RSA PRIVATE KEY" + "-----\nMIIE\n"
	keyBothWays, _ := inUTF16(strings.Repeat("\u4e00", 200) + key)
	for _, content := range [][]byte{utf32(key), keyBothWays[2:]} {
		_, err := File(context.Background(), writeFile(t, "deploy.log", content), Options{})
		requireInvalid(t, err)
	}
}

// UTF-16 without its byte order mark is read as the same text: a log is
// checked, a page and a note go up as UTF-8 with secrets hidden, and a private
// key is refused.
func TestUTF16WithoutAMarkIsReadAsText(t *testing.T) {
	bare := func(text string) map[string][]byte {
		le, be := inUTF16(text)
		return map[string][]byte{"little endian": le[2:], "big endian": be[2:]}
	}
	token := "ghp_" + strings.Repeat("Ab1", 12)
	for order, content := range bare("<p>Café, token " + token + "</p>") {
		for _, name := range []string{"app.log", "page.html", "note.md", "note.txt"} {
			p, err := File(context.Background(), writeFile(t, name, content), Options{})
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "1 secret-looking value(s) (github-token)") {
				t.Errorf("%s, %s: warnings %q", name, order, p.Warnings)
			}
			got := p.Text
			if !p.Inline {
				got = string(checkRef(t, p))
			}
			want := "<p>Café, token [redacted github-token]</p>"
			if name == "app.log" {
				want = string(content)
			}
			if got != want {
				t.Errorf("%s, %s: got %q", name, order, got)
			}
		}
	}
	for order, content := range bare("-----BEGIN RSA PRIVATE KEY" + "-----\nMIIE\n") {
		if _, err := File(context.Background(), writeFile(t, "deploy.log", content), Options{}); err == nil {
			t.Errorf("%s: a private key was taken", order)
		}
	}
}
