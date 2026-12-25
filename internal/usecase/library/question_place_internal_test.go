package library

import "testing"

// In a post with pages a question names a page, a part of a page or a part
// alone, and the place always says the page.
func TestFindPlaceInPages(t *testing.T) {
	paged := Attachment{Template: "@pages", View: []byte(`{"slots":[{"name":"intro"},{"name":"steps"},{"name":"checks"},{"name":"rules"}],
		"pages":[{"id":"start","slots":["intro"]},{"id":"plan","slots":["steps","checks"]},{"id":"sharing","slots":["rules"]}]}`)}
	flat := Attachment{Template: "note", View: []byte(`{"slots":[{"name":"body"}]}`)}
	atts := []Attachment{flat, paged}
	cases := map[string]*Place{
		"plan":           {Attachment: 1, Page: "plan"},
		"#plan/checks":   {Attachment: 1, Page: "plan", Block: "checks"},
		"rules":          {Attachment: 1, Page: "sharing", Block: "rules"},
		"2:sharing":      {Attachment: 1, Page: "sharing"},
		"body":           {Attachment: 0, Block: "body"},
		"file:1":         {Attachment: 0},
		"start/checks":   nil, // the part is on another page
		"nowhere":        nil,
		"1:plan":         nil,
		"plan/":          nil,
		"sharing/rules/": nil,
	}
	for at, want := range cases {
		got, ok := findPlace(at, atts)
		if (want == nil) == ok || (ok && got != *want) {
			t.Errorf("%q is at %+v (found %v), want %+v", at, got, ok, want)
		}
	}
	if hint := partsHint(atts); hint != "Parts: 1:body, 2:start/intro, 2:plan/steps, 2:plan/checks, 2:sharing/rules" {
		t.Errorf("hint %q", hint)
	}
}
