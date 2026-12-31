package sqlstore

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestAttachmentNames(t *testing.T) {
	cases := []struct {
		name string
		in   library.Attachment
		want string
	}{
		{"template keys in order", library.Attachment{Template: "bug-fix", Data: json.RawMessage(`{"root_cause":{"a":1},"fix":[1,{"x":2}]}`)},
			"bug-fix root_cause fix"},
		{"a file", library.Attachment{File: &media.FileRef{Name: "shot.png"}}, "shot.png"},
		{"a file with data and no template", library.Attachment{Data: json.RawMessage(`{"drawing_words":"Station"}`), File: &media.FileRef{Name: "way.excalidraw"}},
			"way.excalidraw"},
		{"data not an object", library.Attachment{Template: "plan", Data: json.RawMessage(`[1,2]`)}, "plan"},
		{"data not JSON", library.Attachment{Template: "plan", Data: json.RawMessage(`not json`)}, "plan"},
		{"cut-off data keeps the keys read", library.Attachment{Template: "plan", Data: json.RawMessage(`{"a":1,"b":`)}, "plan a b"},
		{"nothing", library.Attachment{}, ""},
		{"pages laid out directly", library.Attachment{Template: "@pages", Data: json.RawMessage(`{"$pages":[]}`),
			View: json.RawMessage(`{"pages":[{"id":"a","title":"Link rules","slots":["intro","a_2"]},{"id":"b","title":"Plan","slots":["steps"]}]}`)},
			"pages Link rules Plan intro a_2 steps"},
		{"a template with pages", library.Attachment{Template: "release", Data: json.RawMessage(`{"intro":"x"}`),
			View: json.RawMessage(`{"pages":[{"id":"a","title":"Overview","slots":["intro"]}]}`)}, "release intro Overview"},
	}
	for _, c := range cases {
		if got := AttachmentNames(c.in); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// pagesNamed is an attachment of pages with these titles.
func pagesNamed(titles ...string) library.Attachment {
	v := template.View{Template: template.LayoutName}
	for i, title := range titles {
		v.Pages = append(v.Pages, template.Page{ID: fmt.Sprintf("p%d", i), Title: title, Slots: []string{fmt.Sprintf("p%d_1", i)}})
	}
	view, _ := json.Marshal(v)
	return library.Attachment{Template: template.LayoutName, View: view}
}

// The most and longest page titles a post can have are all kept, also when a
// second version changes every one of them.
func TestTheLongestPageTitlesAreAllKept(t *testing.T) {
	names := ""
	for version := range 2 {
		var titles []string
		for i := range template.MaxPages {
			last := fmt.Sprintf(" v%dp%d", version, i)
			titles = append(titles, strings.Repeat("ệ", template.MaxPageTitleChars-len(last)-6)+fmt.Sprintf("%06d", version*100+i)+last)
		}
		names, _ = MergeBlockNames(names, []string{AttachmentNames(pagesNamed(titles...))})
		for i := range titles {
			if !strings.Contains(names+" ", fmt.Sprintf(" v%dp%d ", version, i)) {
				t.Fatalf("version %d: page %d can't be found by its title", version+1, i+1)
			}
		}
	}
}

// Versions that change one title each add only that one.
func TestANewVersionsPageTitleIsKept(t *testing.T) {
	names := ""
	for v := range 300 {
		titles := []string{fmt.Sprintf("Status of round%d", v)}
		for i := range 53 {
			titles = append(titles, fmt.Sprintf("Checkout decision number %d for the team", i+1))
		}
		names, _ = MergeBlockNames(names, []string{AttachmentNames(pagesNamed(titles...))})
		if !strings.HasSuffix(names, fmt.Sprintf(" round%d", v)) && v > 0 {
			t.Fatalf("version %d: its new page title can't be found", v+1)
		}
	}
}

func TestMergeBlockNames(t *testing.T) {
	cases := []struct {
		current string
		sets    []string
		want    string
		changed bool
	}{
		{"", []string{"bug-fix root_cause"}, "bug-fix root_cause", true},
		{"bug-fix root_cause", []string{"bug-fix root_cause", ""}, "bug-fix root_cause", false},
		{"bug-fix root_cause", []string{"bug-fix", "shot.png"}, "bug-fix root_cause shot.png", true},
		{"plan", []string{"plan steps"}, "plan steps", true},
		{"a", []string{"b", "b"}, "a b", true},
		{"bigplan", []string{"plan"}, "bigplan plan", true}, // whole sets only, not parts of words
	}
	for _, c := range cases {
		got, changed := MergeBlockNames(c.current, c.sets)
		if got != c.want || changed != c.changed {
			t.Errorf("MergeBlockNames(%q, %q) = %q, %v; want %q, %v", c.current, c.sets, got, changed, c.want, c.changed)
		}
	}
	full := strings.Repeat("x", MaxBlockNames-2)
	if got, changed := MergeBlockNames(full, []string{"toolong", "y"}); changed || got != full {
		t.Errorf("past the cap nothing is added: %d chars, changed %v", len(got), changed)
	}
}
