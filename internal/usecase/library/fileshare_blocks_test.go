package library_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A filled template from a file keeps its place among the files, and its
// HTML is made here from its Markdown: the sender's HTML is never kept.
func TestImportKeepsBlocksAndDropsTheirHTML(t *testing.T) {
	f := setup(t)
	pdf := f.Upload("notes.pdf", media.TypePDF, []byte("%PDF-notes"))
	view := json.RawMessage(`{"template":"progress","version":1,"slots":[
		{"name":"summary","block":"text","label":"Summary","value":{"md":"halfway","html":"<script>x</script>"}}]}`)
	in := library.Imported{Title: "Notes", Files: []media.FileRef{pdf},
		Blocks: []library.ImportedBlock{{Index: 1, Data: json.RawMessage(`{"summary":"halfway"}`), View: view}}}
	out, err := f.Library.Import(ctx, f.owner, in)
	if err != nil {
		t.Fatal(err)
	}
	v, err := f.Library.ThreadView(ctx, f.owner, out.ArtifactID)
	if err != nil {
		t.Fatal(err)
	}
	atts := v.Posts[0].Attachments
	if len(atts) != 2 || atts[0].File == nil || atts[1].Template != "progress" || atts[1].Index != 1 {
		t.Fatalf("attachments: %+v", atts)
	}
	if got := string(atts[1].Data); strings.Contains(got, "script") || !strings.Contains(got, "<p>halfway</p>") {
		t.Errorf("the view kept the sender's HTML: %s", got)
	}
	for name, blocks := range map[string][]library.ImportedBlock{
		"out of place": {{Index: 5, Data: json.RawMessage(`{}`), View: view}},
		"same place":   {{Index: 0, Data: json.RawMessage(`{}`), View: view}, {Index: 0, Data: json.RawMessage(`{}`), View: view}},
		"no template":  {{Index: 0, Data: json.RawMessage(`{}`), View: json.RawMessage(`{"slots":[]}`)}},
		"not a view":   {{Index: 0, Data: json.RawMessage(`{}`), View: json.RawMessage(`[]`)}},
		"bad data":     {{Index: 0, Data: json.RawMessage(`{`), View: view}},
	} {
		in.Blocks = blocks
		if _, err := f.Library.Import(ctx, f.owner, in); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The longest note an agent may post opens from a file too, in any script.
func TestImportKeepsTheLongestNote(t *testing.T) {
	f := setup(t)
	text := strings.Repeat("語", template.MaxDocumentChars)
	in := library.Imported{Title: "Notes", Blocks: []library.ImportedBlock{{Data: json.RawMessage(`{"body":"` + text + `"}`),
		View: json.RawMessage(`{"template":"note","version":1,"slots":[{"name":"body","block":"text","label":"Text","value":{"md":"` + text + `"}}]}`)}}}
	out, err := f.Library.Import(ctx, f.owner, in)
	if err != nil {
		t.Fatal(err)
	}
	v, err := f.Library.ThreadView(ctx, f.owner, out.ArtifactID)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(v.Posts[0].Attachments[0].Data); !strings.Contains(got, "<p>"+text+"</p>") {
		t.Fatalf("the note was cut: %d bytes", len(got))
	}
}
