package cadenzafile

import (
	"strings"
	"testing"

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
