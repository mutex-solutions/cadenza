package library_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/markdown"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Every way to write an attached picture points at the same file here and in
// the editor's Preview, which reads the same cases (markdown-preview.test.ts).
func TestInlinePictureCases(t *testing.T) {
	raw, err := os.ReadFile("../../../client/packages/app-state/src/artifact/inline-pictures.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Files []media.FileRef `json:"files"`
		Cases []struct{ Image, SHA256 string }
	}
	if err := json.Unmarshal(raw, &cases); err != nil || len(cases.Cases) == 0 {
		t.Fatalf("cases: %v", err)
	}
	for _, c := range cases.Cases {
		want := "<p><img src=\"" + library.FileScheme + c.SHA256 + "\" alt=\"pic\"></p>\n"
		got := library.RenderWithFiles(markdown.New(), "![pic]("+c.Image+")", cases.Files)
		if c.SHA256 != "" && got != want || c.SHA256 == "" && got == want {
			t.Errorf("%s: %s", c.Image, got)
		}
	}
}
