package sqlstore

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func lines(parts []SearchPart) string {
	var b strings.Builder
	for _, p := range parts {
		fmt.Fprintf(&b, "%s %s %q %q %d: %s\n", p.Kind, p.Ref, p.PageID, p.PageTitle, p.Pos, p.Words)
	}
	return b.String()
}

// A version's text is its summary and the strings in its templates' data:
// never a key, a number, or anything of a file reference. A plain file and
// data that is no JSON have none.
func TestPostPartsTakeTextOnly(t *testing.T) {
	p := &library.Post{ID: "p_1", Summary: "Ship it", Attachments: []library.Attachment{
		{Template: "notes", Data: []byte(`{"zeta": "last", "alpha": ["Tàu về", {"deep": "inner", "n": 3, "ok": true}],
"shot": {"sha256": "abc", "name": "pier.png", "type": "image/png"}}`)},
		{Template: "broken", Data: []byte(`{"body": `)},
		{Template: "list", Data: []byte(`["top", "level"]`)},
		{Data: []byte(`{"body": "a file has no text"}`)},
	}}
	want := `text p_1 "" "" 0: ship it
text p_1 "" "" 1: tàu tau về ve inner last
`
	if got := lines(PostParts(p)); got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
	p.Question = true
	if got := PostParts(p); len(got) != 2 || got[0].Kind != librarydomain.FoundQuestion {
		t.Errorf("a question post gives %v", got)
	}
}

// A drawing with a text beside it is found by both, whether or not the file
// was read along.
func TestPostPartsTakeTheWordsInsideADrawing(t *testing.T) {
	p := &library.Post{ID: "p_1", Summary: "A parcel", Attachments: []library.Attachment{{Data: []byte(`{"drawing_words": "Station"}`)}}}
	want := `text p_1 "" "" 0: a parcel
text p_1 "" "" 1: station
`
	if got := lines(PostParts(p)); got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
}

// Pages written directly give a row per page, with its title, group, labels
// and values; ids, names and block kinds are not text.
func TestPostPartsOfWrittenPages(t *testing.T) {
	p := &library.Post{ID: "p_1", Attachments: []library.Attachment{{Template: "@pages", Data: []byte(`{"$pages": [
{"id": "start", "title": "Overview", "blocks": [{"name": "intro", "block": "text", "value": "Read on"}]},
"not a page",
{"id": "plan", "title": "Kế hoạch", "group": "Details", "blocks": [
  {"name": "steps", "block": "list", "label": "Build order", "folded": true, "value": ["One", {"text": "Two", "done": false}]}, 7]},
{"id": "empty", "title": "", "blocks": []}]}`)}}}
	want := `text p_1 "start" "Overview" 0: overview read on
text p_1 "plan" "Kế hoạch" 1: kế ke hoạch hoach details build order one two
`
	if got := lines(PostParts(p)); got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
}

// A saved template's pages come from its stored view; a slot on no page is
// kept, without a page. A view without pages gives one row.
func TestPostPartsOfMappedPages(t *testing.T) {
	data := []byte(`{"intro": "Welcome", "steps": ["Dredge"], "checks": "Sound", "stray": "Loose"}`)
	paged := []byte(`{"slots": [{"name": "intro"}], "pages": [{"id": "a", "title": "First", "slots": ["intro"]},
{"id": "b", "title": "Second", "group": "More", "slots": ["steps", "checks", "missing"]}]}`)
	p := &library.Post{ID: "p_1", Attachments: []library.Attachment{{Template: "review", Data: data, View: paged}}}
	want := `text p_1 "a" "First" 0: first welcome
text p_1 "b" "Second" 1: second more dredge sound
text p_1 "" "" 2: loose
`
	if got := lines(PostParts(p)); got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
	for _, view := range []string{`{"slots": []}`, `{"pages": []}`, `not json`, ``} {
		p.Attachments[0].View = []byte(view)
		if got, want := lines(PostParts(p)), "text p_1 \"\" \"\" 0: sound welcome dredge loose\n"; got != want {
			t.Errorf("view %q: got %q, want %q", view, got, want)
		}
	}
}

// A place with more words than a row holds continues in the next row, with
// no word cut and none lost; a place with no word has no row.
func TestPartsCutLongPlaces(t *testing.T) {
	var b strings.Builder
	for i := range 11000 {
		fmt.Fprintf(&b, "w%06d ", i)
	}
	got := ReplyParts(&library.Reply{ID: "r_1", Text: b.String()})
	if len(got) != 3 {
		t.Fatalf("%d rows, want 3", len(got))
	}
	var all []string
	for i, p := range got {
		if len(p.Words) > MaxPartWords || p.Pos != i || strings.HasPrefix(p.Words, " ") || strings.HasSuffix(p.Words, " ") || strings.Contains(p.Words, "  ") {
			t.Errorf("row %d: %d bytes, pos %d", i, len(p.Words), p.Pos)
		}
		all = append(all, p.Words)
	}
	if strings.Join(all, " ") != strings.TrimSpace(b.String()) {
		t.Error("cutting lost or changed words")
	}
	for name, parts := range map[string][]SearchPart{
		"reply":    ReplyParts(&library.Reply{ID: "r", Text: " ... "}),
		"agent":    AgentReplyParts("r", ""),
		"question": QuestionParts(&library.Question{ID: "q", Text: "?"}),
	} {
		if len(parts) != 0 {
			t.Errorf("%s without words gives %v", name, parts)
		}
	}
	q := &library.Question{ID: "q_1", Text: "Which quay?", Choices: []string{"North", "South"},
		Detail: library.QuestionDetail{Key: "k1", Group: "Harbour", Recommend: "North", Reason: "Deep water", Proposal: "Moor at noon", ProposalHTML: "<p>Moor</p>"}}
	if got := lines(QuestionParts(q)); got != "question q_1 \"\" \"\" 0: harbour which quay north south moor at noon deep water\n" {
		t.Errorf("question: %q", got)
	}
	if got := lines(append(ReplyParts(&library.Reply{ID: "r_1", Choice: "North", Text: "the tide", Decision: "reject", Note: "too shallow"}), AgentReplyParts("r_1", "Booked")...)); got != "answer r_1 \"\" \"\" 0: north the tide too shallow\nreply r_1 \"\" \"\" 0: booked\n" {
		t.Errorf("reply: %q", got)
	}
}

// Settings of a block that no app draws as words are not text: a callout's
// tone and a chart's drawing rules. Searching "danger" or "nominal" must not
// find an artifact that shows neither.
func TestPostPartsLeaveOutSettings(t *testing.T) {
	p := &library.Post{ID: "p_1", Attachments: []library.Attachment{{Template: "data-report",
		Data: []byte(`{"advice": {"tone": "danger", "text": "Stay put"},
"chart": {"$schema": "https://vega.github.io/schema/vega-lite/v5.json", "mark": "bar", "data": {"values": [{"week": "Monday", "users": 3}]},
  "encoding": {"x": {"field": "week", "type": "nominal"}, "y": {"field": "users", "type": "quantitative"}}}}`),
		View: []byte(`{"slots": [{"name": "advice", "block": "callout"}, {"name": "chart", "block": "chart"}]}`)}}}
	got := " " + strings.ReplaceAll(lines(PostParts(p)), "\n", " ")
	for _, shown := range []string{"stay", "monday"} {
		if !strings.Contains(got, " "+shown+" ") {
			t.Errorf("%q is shown but not indexed: %s", shown, got)
		}
	}
	for _, hidden := range []string{"danger", "nominal", "quantitative", "https", "json"} {
		if strings.Contains(got, " "+hidden+" ") {
			t.Errorf("%q is a setting nobody sees, but it is indexed: %s", hidden, got)
		}
	}
}

// Each block gives the words the apps draw for it, on a page written
// directly as in a template's slot. A block added to the template package
// needs a case here.
func TestBlockText(t *testing.T) {
	const file = `{"file": {"sha256": "abc", "size": 1, "type": "image/webp", "name": "pier.webp"}`
	cases := map[template.Block]struct{ value, want string }{
		template.BlockText:      {`"Some **words**"`, "some words"},
		template.BlockCallout:   {`{"tone": "danger", "text": "Stay put"}`, "stay put"},
		template.BlockChecklist: {`[{"text": "Write tests", "done": true}]`, "write tests"},
		template.BlockList:      {`["One", "Two"]`, "one two"},
		template.BlockImage:     {file + `}`, ""},
		template.BlockVideo:     {file + `}`, ""},
		template.BlockFile:      {file + `}`, ""},
		template.BlockWebpage:   {file + `}`, ""},
		template.BlockGallery:   {`[` + file + `, "caption": "Home screen"}]`, "home screen"},
		template.BlockCompare:   {`{"before": ` + file + `}, "after": ` + file + `}, "caption": "The pier"}`, "the pier"},
		template.BlockTable:     {`{"columns": ["Name", "Value"], "rows": [["mole", 1250], ["quay", -2.75], [null, true]]}`, "name value mole 1250 1 250 quay 2 75"},
		template.BlockMetrics: {`[{"label": "Signups", "value": 12, "before": "9 a day", "delta": 33, "unit": "people", "good": "down"}]`,
			"signups 12 9 a day 33 people"},
		template.BlockCode:    {`{"language": "go", "code": "x := 1", "filename": "main.go"}`, "main go x 1"},
		template.BlockDiff:    {`{"diff": "@@ -1 +1 @@\n-old\n+new", "filename": "x.txt"}`, "x txt 1 old new"},
		template.BlockDiagram: {`{"mermaid": "graph TD; Pier-->Boat"}`, "graph td pier boat"},
		template.BlockLinks:   {`[{"title": "The spec", "url": "https://go.dev/ref"}]`, "the spec"},
		template.BlockChoices: {`[{"title": "North", "text": "Why", "pros": ["fast"], "cons": ["dear"]}]`, "north why fast dear"},
		template.BlockChart: {`{"title": {"text": "Boats", "subtitle": ["per", "week"]}, "usermeta": {"title": "hidden1"},
"transform": [{"calculate": "hidden2", "as": "hidden3"}], "data": {"values": [{"port": "Hue", "n": 3}]},
"layer": [{"mark": {"type": "text", "text": "Peak"}, "encoding": {"x": {"field": "port", "type": "nominal", "sort": {"field": "hidden4"}},
"y": {"field": "n", "axis": {"title": "Arrivals", "format": "hidden5"}}, "color": {"field": "kind", "title": null}}}]}`,
			"hue port arrivals peak per week boats"},
	}
	for _, b := range template.Blocks() {
		c, ok := cases[b]
		if !ok {
			t.Errorf("block %s has no case", b)
			continue
		}
		slot := &library.Post{ID: "p", Attachments: []library.Attachment{{Template: "x", Data: []byte(`{"s": ` + c.value + `}`),
			View: []byte(`{"slots": [{"name": "s", "block": "` + string(b) + `"}]}`)}}}
		page := &library.Post{ID: "p", Attachments: []library.Attachment{{Template: "@pages",
			Data: []byte(`{"$pages": [{"id": "a", "blocks": [{"block": "` + string(b) + `", "value": ` + c.value + `}]}]}`)}}}
		for in, p := range map[string]*library.Post{"a slot": slot, "a page": page} {
			got := ""
			for _, part := range PostParts(p) {
				got += part.Words
			}
			if got != c.want {
				t.Errorf("%s in %s: %q, want %q", b, in, got, c.want)
			}
		}
	}
}

// A slot may be named like a field of a file reference.
func TestPostPartsOfASlotNamedLikeAFileField(t *testing.T) {
	p := &library.Post{ID: "p_1", Attachments: []library.Attachment{{Template: "digest", Data: []byte(`{"sha256": "checksum", "body": "lighthouse"}`)}}}
	if got := lines(PostParts(p)); got != "text p_1 \"\" \"\" 0: lighthouse checksum\n" {
		t.Errorf("got %q", got)
	}
}
