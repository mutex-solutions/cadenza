package template

import (
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
)

var photoCard = CustomBlock{Name: "photo-card", Fields: []Field{
	{Name: "file", Type: "picture"},
	{Name: "photo", Type: "picture"},
	{Name: "rows", Type: "list", Fields: []Field{{Name: "photo", Type: "picture"}}},
}, HTML: "<b>x</b>"}

func photoCards(name string) (*CustomBlock, int, bool) {
	return &photoCard, 1, name == photoCard.Name
}

// The files in a page's data are open to whoever may see the page, so a
// picture value names the picture it shows and no other file.
func TestAPictureInABlockNamesOnlyItself(t *testing.T) {
	other := strings.Repeat("b", 64)
	beside := `{"sha256":"` + other + `","size":1,"type":"image/webp","name":"b.webp"}`
	with := func(extra string) string { return strings.TrimSuffix(webp, "}") + "," + extra + "}" }
	bad := map[string]string{
		"block pictures":         with(`"block":{"name":"ab","version":1,"data":{},"pictures":[` + beside + `]}`),
		"a drawing":              with(`"drawing":{"svg":"` + other + `","shapes":1}`),
		"the same in capitals":   with(`"Drawing":{"svg":"` + other + `","shapes":1}`),
		"a file beside it":       `{"file":` + webp + `,"more":{"file":` + beside + `}}`,
		"a list of files":        `{"file":` + webp + `,"more":[{"file":` + beside + `}]}`,
		"another hash around it": `{"file":` + webp + `,"sha256":"` + other + `"}`,
		"another preview":        `{"file":` + webp + `,"preview_sha256":"` + other + `"}`,
		"a file inside it":       with(`"file":` + beside),
	}
	good := map[string]string{
		"a picture":               webp,
		"a picture as file":       `{"file":` + webp + `}`,
		"with a preview":          with(`"preview_sha256":"` + sha + `","width":3,"height":4`),
		"a word nobody asked for": `{"file":` + with(`"note":"x","drawing":null`) + `,"alt":"A dog"}`,
	}
	check := func(value string) map[string][]media.FileRef {
		out := map[string][]media.FileRef{}
		for where, data := range map[string]string{"file": `{"file":` + value + `}`, "photo": `{"photo":` + value + `}`, "row": `{"rows":[{"photo":` + value + `}]}`} {
			alone := SingleBlock(photoCard.Name, 1, photoCards)
			if view, err := alone.Render(raw(data), upperRenderer{}); err == nil {
				out[where] = append(ViewFiles(view), DataFiles(view, raw(data))...)
			}
			slot := Definition{Name: "t", Slots: []Slot{{Name: "x", Block: "photo-card", Required: true, Label: "X"}}, blocks: photoCards}
			data = `{"x":` + data + `}`
			if view, err := slot.Render(raw(data), upperRenderer{}); err == nil {
				out[where+" in a slot"] = append(ViewFiles(view), DataFiles(view, raw(data))...)
			}
		}
		return out
	}
	for name, value := range bad {
		for where, files := range check(value) {
			t.Errorf("%s as %s was accepted; the page's files: %+v", name, where, files)
		}
	}
	for name, value := range good {
		if got := check(value); len(got) != 6 {
			t.Errorf("%s was accepted in %d of 6 places", name, len(got))
		}
	}
}

// Data is what somebody sent. What a file is made of is only in the View,
// which the server wrote.
func TestFilesInDataBringNoOthers(t *testing.T) {
	other := strings.Repeat("b", 64)
	view := raw(`{"template":"t","slots":[{"name":"x","block":"webpage","value":{}}]}`)
	for _, extra := range []string{`"block":{"pictures":[{"sha256":"` + other + `"}]}`, `"drawing":{"png":"` + other + `"}`} {
		got := DataFiles(view, raw(`{"x":{"file":`+strings.TrimSuffix(webp, "}")+","+extra+`}}}`))
		if len(got) != 1 || slices.ContainsFunc(got, func(f media.FileRef) bool { return f.HasHash(other) }) {
			t.Errorf("%s: %+v", extra, got)
		}
	}
}
