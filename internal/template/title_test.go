package template

import (
	"encoding/json"
	"strings"
	"testing"
)

type asIs struct{}

func (asIs) Render(md string) string { return md }

func TestViewTitleNeedsOnlyTheStart(t *testing.T) {
	long := strings.Repeat("😀", 80)
	escaped := `{"template":"` + strings.Repeat("a", 40) + `","version":50,"title":"` + strings.Repeat(`\ud83d\ude00`, 80) + `","slots":[]}`
	if len(escaped[:strings.Index(escaped, `,"slots"`)]) > ViewTitleBytes {
		t.Fatal("the longest title doesn't fit")
	}
	for in, want := range map[string]string{
		`{"template":"a","version":1,"title":"Báo cáo","slots":[{"na`: "Báo cáo",
		escaped: long,
		`{"template":"a","slots":[{"title":"no"}]}`:  "",
		`{"template":"a","title":"left\u202eright"}`: "",
		`{"template":"a","title":"cut o`:             "",
		`{"template":"a","title":5}`:                 "",
		`[]`:                                         "", ``: "",
	} {
		if got := ViewTitle([]byte(in)); got != want {
			t.Errorf("%s gives %q", in, got)
		}
	}
}

func TestAViewFromElsewhereKeepsOnlyAGoodTitle(t *testing.T) {
	for title, want := range map[string]string{`"Báo cáo"`: "Báo cáo", `"a\u202eb"`: "", `"a\nb"`: "", `5`: "", `"` + strings.Repeat("a", 81) + `"`: ""} {
		view, err := Rerender(json.RawMessage(`{"template":"week","version":1,"title":`+title+`,"slots":[{"name":"a","block":"text","label":"A","value":{"md":"x"}}]}`), asIs{})
		if err != nil || ViewTitle(view) != want || !strings.Contains(string(view), `"md":"x"`) {
			t.Errorf("%s: %s %v", title, view, err)
		}
	}
}

func TestAnAddedBlockIsCalledByItsTitle(t *testing.T) {
	view := json.RawMessage(`{"template":"note","slots":[{"added":true,"name":"added_1","block":"webpage","label":"","value":{"file":{"block":{"name":"the-tuan","title":"Thẻ tuần","version":1},"sha256":"x"}}}]}`)
	for name, f := range map[string]func(json.RawMessage) (json.RawMessage, error){"viewer": ForViewer, "older host": WithoutBlocks} {
		out, err := f(view)
		if err != nil || !strings.Contains(string(out), `"label":"Thẻ tuần"`) {
			t.Errorf("%s: %s %v", name, out, err)
		}
	}
}
