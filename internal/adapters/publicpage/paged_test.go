package publicpage

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

const pagedSlots = `"slots":[
 {"name":"intro","block":"text","label":"Review","value":{"md":"x","html":"<p>See <a href=\"#plan/checks\">checks</a></p>"}},
 {"name":"steps","block":"text","label":"Plan / Build order","heading":"Build <order>","value":{"md":"x","html":"<p>Set the rules</p>"}},
 {"name":"checks","block":"text","label":"Plan / How we check","heading":"How we check","folded":true,"value":{"md":"x","html":"<p>Change a plan</p>"}}]`

// Without script a copy shows every page one after the other, each with
// its title and the ids its links name; a folded part is closed but there.
func TestPagesDrawOneAfterTheOther(t *testing.T) {
	raw := `{"template":"@pages",` + pagedSlots + `,"pages":[
 {"id":"start","title":"Review & more","slots":["intro"]},
 {"id":"plan","title":"Plan","slots":["steps","checks"]}]}`
	got := string(slotsHTML(json.RawMessage(raw), &drawnPage{base: "/p/s"}))
	for _, want := range []string{
		`<section class="page" id="start"><h2>Review &amp; more</h2><div class="slot" data-block="text" id="start/intro"><div class="md">`,
		`<a href="#plan/checks">checks</a>`,
		`<section class="page" id="plan"><h2>Plan</h2>`,
		`id="plan/steps"><h3>Build &lt;order&gt;</h3>`,
		`<details><summary>How we check</summary><div id="plan/checks"><div class="md"><p>Change a plan</p></div></div></details>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	// The labels are for readers without pages; a part without a heading has none.
	for _, not := range []string{"Plan / Build order", "<h3>Review</h3>"} {
		if strings.Contains(got, not) {
			t.Errorf("drew %q in:\n%s", not, got)
		}
	}
	if strings.Index(got, `id="start"`) > strings.Index(got, `id="plan"`) {
		t.Error("pages are out of order")
	}
}

// The names of choices come one level under what they stand in: a part's
// heading, or the page's title when the part has none or is folded.
func TestChoicesComeUnderTheirPart(t *testing.T) {
	ways := `"block":"choices","value":[{"title":"First"}]`
	raw := `{"slots":[{"name":"a","label":"A","heading":"Which",` + ways + `},{"name":"b","label":"B",` + ways + `}],"pages":[{"id":"plan","title":"Plan","slots":["a","b"]}]}`
	headings := regexp.MustCompile(`<h\d>[^<]*`)
	for raw, want := range map[string]string{
		raw: "<h2>Plan <h3>Which <h4>First <h3>First",
		`{"slots":[{"name":"a","label":"Ways",` + ways + `}]}`: "<h2>Ways <h3>First",
	} {
		if got := strings.Join(headings.FindAllString(string(slotsHTML(json.RawMessage(raw), &drawnPage{base: "/p/s"})), -1), " "); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

// A page map that doesn't fit the slots is not trusted: every part still
// shows, as one list under its label.
func TestPagesThatDontFitDrawFlat(t *testing.T) {
	for name, pages := range map[string]string{
		"unknown slot":    `[{"id":"a","title":"A","slots":["intro","steps","checks","ghost"]}]`,
		"slot left out":   `[{"id":"a","title":"A","slots":["intro"]}]`,
		"slot twice":      `[{"id":"a","title":"A","slots":["intro","intro","steps"]},{"id":"b","title":"B","slots":["checks"]}]`,
		"page id twice":   `[{"id":"a","title":"A","slots":["intro"]},{"id":"a","title":"B","slots":["steps","checks"]}]`,
		"bad page id":     `[{"id":"a\" onclick=\"x","title":"A","slots":["intro","steps","checks"]}]`,
		"no pages at all": `[]`,
	} {
		got := string(slotsHTML(json.RawMessage(`{"template":"@pages",`+pagedSlots+`,"pages":`+pages+`}`), &drawnPage{base: "/p/s"}))
		if strings.Contains(got, `class="page"`) || strings.Contains(got, "onclick") {
			t.Errorf("%s: drew pages:\n%s", name, got)
		}
		for _, want := range []string{"<h2>Review</h2>", "<h2>Plan / Build order</h2>", "<h2>Plan / How we check</h2>", "Change a plan"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: missing %q in:\n%s", name, want, got)
			}
		}
	}
}

// A page named like one of the page's own elements gets no id, so the
// page script still finds the element it looks for.
func TestPageNamedLikeThePagesOwnElementHasNoID(t *testing.T) {
	raw := `{"slots":[{"name":"a","block":"text","label":"A","value":{"html":"<p>x</p>"}}],"pages":[{"id":"cz-view","title":"View","slots":["a"]}]}`
	for _, id := range []string{"cz-view", "cz-placed", "cz-viewer-styles", "cz-pages-styles", "cz-media-styles"} {
		got := string(slotsHTML(json.RawMessage(strings.Replace(raw, "cz-view", id, 1)), &drawnPage{base: "/p/s"}))
		if !strings.Contains(got, `<section class="page"><h2>View</h2>`) || strings.Contains(got, `id="`+id+`"`) {
			t.Errorf("%s: got:\n%s", id, got)
		}
	}
}

// A browser opens a closed <details> by itself for a target inside it, not
// for one around it: the id a link names has to sit inside.
func TestALinkToAFoldedPartOpensItWithoutScript(t *testing.T) {
	raw := `{"template":"@pages",` + pagedSlots + `,"pages":[{"id":"plan","title":"Plan","slots":["intro","steps","checks"]}]}`
	got := string(slotsHTML(json.RawMessage(raw), &drawnPage{base: "/p/s"}))
	summary, id := strings.Index(got, "How we check</summary>"), strings.Index(got, `id="plan/checks"`)
	if summary < 0 || id < summary {
		t.Errorf("the id of a folded part is outside what folds:\n%s", got)
	}
}
