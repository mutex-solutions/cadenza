package template

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// numbered is a stored file reference with a hash of its own.
func numbered(n int, typ string) string {
	return fmt.Sprintf(`{"file": {"sha256": "%064x", "size": 9, "type": %q, "name": "f%d"}}`, n, typ, n)
}

// filled is one valid stored value per block; a new block needs one here, so
// its files can't be forgotten in ViewFiles.
var filled = map[Block]string{
	BlockText:      `"text"`,
	BlockCallout:   `{"text": "note"}`,
	BlockChecklist: `[{"text": "a"}]`,
	BlockList:      `["a"]`,
	BlockImage:     numbered(1, media.TypeWebP),
	BlockGallery:   `[` + numbered(2, media.TypeWebP) + `,` + numbered(3, media.TypeWebP) + `]`,
	BlockCompare:   `{"before": ` + numbered(4, media.TypeWebP) + `, "after": ` + numbered(5, media.TypeWebP) + `}`,
	BlockVideo:     numbered(6, media.TypeMP4),
	BlockChart:     `{"mark": "bar", "data": {"values": [{"name": "a", "sha256": "` + sha + `", "file": {"sha256": "abc123"}}, ` + numbered(9, media.TypePDF) + `]}}`,
	BlockTable:     `{"columns": ["a"], "rows": [["` + sha + `"]]}`,
	BlockMetrics:   `[{"label": "a", "value": 1}]`,
	BlockCode:      `{"code": "x"}`,
	BlockDiff:      `{"diff": "--- a\n+++ b\n@@ -1 +1 @@\n-a\n+b"}`,
	BlockDiagram:   `{"mermaid": "graph TD; A-->B"}`,
	BlockFile:      numbered(7, media.TypePDF),
	BlockWebpage:   numbered(8, media.TypeHTML),
	BlockLinks:     `[{"title": "a", "url": "https://a.example"}]`,
	BlockChoices:   `[{"title": "a"}, {"title": "b"}]`,
}

// A View's files are exactly the ones its validation found: every file block
// gives its files, and a chart's rows are never read as files.
func TestViewFilesAreTheValidatedFiles(t *testing.T) {
	total := 0
	for _, b := range Blocks() {
		d := oneSlot(b)
		data := raw(`{"x": ` + filled[b] + `}`)
		res, err := d.Validate(data, Remote)
		if err != nil {
			t.Fatalf("%s: %v", b, err)
		}
		view, err := d.Render(data, upperRenderer{})
		if err != nil {
			t.Fatalf("%s: %v", b, err)
		}
		if got := ViewFiles(view); !reflect.DeepEqual(got, res.Refs) {
			t.Errorf("%s: view files %+v, want %+v", b, got, res.Refs)
		}
		if got := DataFiles(view, data); !reflect.DeepEqual(got, res.Refs) {
			t.Errorf("%s: data files %+v, want %+v", b, got, res.Refs)
		}
		total += len(res.Refs)
	}
	if total != 8 {
		t.Fatalf("%d files in all blocks, want 8", total)
	}
}

func TestFilledBlockTravelsAsHTML(t *testing.T) {
	view := json.RawMessage(`{"slots":[{"name":"one","block":"webpage","value":{"file":{"sha256":"abc","name":"week.html","block":{"name":"weekly","version":1,"data":{"day":"Monday"}}}}}]}`)
	out, err := ForViewer(view)
	if err != nil || strings.Contains(string(out), "Monday") || !strings.Contains(string(out), "weekly") {
		t.Errorf("viewer: %s, %v", out, err)
	}
	out, err = WithoutBlocks(view)
	if err != nil || strings.Contains(string(out), "weekly") || !strings.Contains(string(out), "week.html") {
		t.Errorf("older host: %s, %v", out, err)
	}
}

// A block from a newer server is searched whole, so its files are kept; a
// file shown twice counts once.
func TestViewFilesOfUnknownBlocks(t *testing.T) {
	audio := numbered(1, media.TypeOctetStream)
	view := raw(`{"template":"t","slots":[{"name":"a","block":"audio","value":{"tracks":[` + audio + `]}},{"name":"b","block":"file","value":` + audio + `}]}`)
	if got := ViewFiles(view); len(got) != 1 || got[0].Name != "f1" {
		t.Fatalf("view files %+v", got)
	}
	if got := DataFiles(view, raw(`{"a":{"tracks":[`+audio+`]},"new":`+numbered(2, media.TypePDF)+`}`)); len(got) != 2 {
		t.Fatalf("data files %+v", got)
	}
	for _, bad := range []string{``, `[]`, `{`, `{"slots":[{"block":"image","value":"x"},{"block":"gallery","value":{}},{"block":"compare","value":[]}]}`} {
		if got := ViewFiles(raw(bad)); got != nil {
			t.Errorf("%q: %+v", bad, got)
		}
	}
}

// A chart row that names an uploaded file by its path keeps the path.
func TestReplacePathsLeavesChartsAlone(t *testing.T) {
	d := Definition{Name: "t", Slots: []Slot{{Name: "shot", Block: BlockImage, Label: "S"}, {Name: "sizes", Block: BlockChart, Label: "C"}}}
	out, err := d.ReplacePaths(raw(`{"shot": {"file": "a.png"}, "sizes": {"data": {"values": [{"file": "a.png", "size": 1}]}}}`),
		map[string]media.FileRef{"a.png": {SHA256: sha, Size: 1, Type: media.TypeWebP, Name: "a.webp"}})
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]json.RawMessage
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(v["shot"]), sha) || !strings.Contains(string(v["sizes"]), `"file":"a.png"`) {
		t.Fatalf("replaced: %s", out)
	}
}

// Data is stored with the types its View has, wherever a block shows a file,
// also one shown twice; a chart's rows and data that is right already stay
// as they were sent.
func TestStoredData(t *testing.T) {
	stored := `{"file": {"sha256": "` + sha + `", "size": 9, "type": "application/octet-stream", "name": "a.md"}}`
	read := strings.Replace(stored, "application/octet-stream", "text/markdown", 1)
	d := Definition{Name: "t", Slots: []Slot{{Name: "one", Block: BlockFile, Label: "A"}, {Name: "two", Block: BlockFile, Label: "B"}, {Name: "sizes", Block: BlockChart, Label: "C"}}}
	chart := `"sizes": {"mark": "bar", "data": {"values": [` + read + `, {"n": 12345678901234567890}]}}`
	data := raw(`{"one": ` + read + `, "two": ` + read + `, ` + chart + `}`)
	view, err := d.Render(data, upperRenderer{})
	if err != nil {
		t.Fatal(err)
	}
	out, err := StoredData(view, data)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := oneForm(t, out), oneForm(t, raw(`{"one": `+stored+`, `+chart+`, "two": `+stored+`}`)); got != want {
		t.Errorf("stored data\n%s, want\n%s", got, want)
	}
	same := raw(`{ "two": ` + stored + `, ` + chart + ` }`)
	if out, err := StoredData(view, same); err != nil || string(out) != string(same) {
		t.Errorf("data that is right already became %s, %v", out, err)
	}
}

// oneForm is data in one form: keys sorted, no spaces, numbers exact.
func oneForm(t *testing.T, data json.RawMessage) string {
	t.Helper()
	v, err := decodeJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	out, err := encode(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
