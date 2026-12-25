package template

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const pagedDef = `{"name": "release-review", "use_for": "A release", "guide": "Fill it.",
  "slots": [{"name": "intro", "block": "text", "required": true}, {"name": "steps", "block": "list"}, {"name": "checks", "block": "text", "folded": true}],
  "pages": %s,
  "example": {"intro": "Read the [plan](#plan/steps)."}}`

func TestTemplateWithPages(t *testing.T) {
	d, err := ParseDefinition(raw(fmt.Sprintf(pagedDef, `[{"id": "start", "title": "Review", "slots": ["intro"]}, {"id": "plan", "title": "Plan", "group": "Details", "slots": ["steps", "checks"]}]`)))
	if err != nil {
		t.Fatal(err)
	}
	out, err := d.Render(raw(`{"intro": "Read the [plan](#plan/checks).", "checks": "Run it."}`), linkRenderer{})
	if err != nil {
		t.Fatal(err)
	}
	var v View
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatal(err)
	}
	want := []Page{{ID: "start", Title: "Review", Slots: []string{"intro"}}, {ID: "plan", Title: "Plan", Group: "Details", Slots: []string{"checks"}}}
	if fmt.Sprint(v.Pages) != fmt.Sprint(want) {
		t.Errorf("pages = %v, want %v (an empty slot is not listed)", v.Pages, want)
	}
	if s := v.Slots[1]; s.Label != "Plan / Checks" || s.Heading != "Checks" || !s.Folded {
		t.Errorf("slot = %+v", s)
	}

	// A link to a slot left empty points to nothing.
	_, err = d.Render(raw(`{"intro": "Read the [plan](#plan/steps).", "checks": "Run it."}`), linkRenderer{})
	ke := kerr(t, err)
	mustContain(t, ke.Msg, `slot "intro": link "#plan/steps" points to nothing in this post`)
	mustContain(t, ke.Fix, "#start, #start/intro, #plan, #plan/checks")

	// A page whose slots are all empty is left out, and so is a link to it.
	out, err = d.Render(raw(`{"intro": "Only this."}`), linkRenderer{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), `"plan"`) {
		t.Errorf("an empty page must be left out: %s", out)
	}
}

func TestTemplatePagesMustListEverySlotInOrder(t *testing.T) {
	for name, tc := range map[string]struct{ pages, msg string }{
		"missing slot": {`[{"id": "a", "title": "A", "slots": ["intro", "steps"]}]`, `slot "checks" is missing or out of place`},
		"out of order": {`[{"id": "a", "title": "A", "slots": ["steps", "intro", "checks"]}]`, `slot "intro" is missing or out of place`},
		"twice":        {`[{"id": "a", "title": "A", "slots": ["intro", "steps", "checks", "intro"]}]`, `"intro" is not a slot or is listed twice`},
		"empty page":   {`[{"id": "a", "title": "A", "slots": ["intro", "steps", "checks"]}, {"id": "b", "title": "B", "slots": []}]`, "page 2 lists no slots"},
		"same id":      {`[{"id": "a", "title": "A", "slots": ["intro"]}, {"id": "a", "title": "B", "slots": ["steps", "checks"]}]`, `page id "a" is used twice`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseDefinition(raw(fmt.Sprintf(pagedDef, tc.pages)))
			mustContain(t, kerr(t, err).Msg, tc.msg)
		})
	}
	_, err := ParseDefinition(raw(strings.Replace(fmt.Sprintf(pagedDef, `[]`), `"pages": [],`, "", 1)))
	mustContain(t, kerr(t, err).Msg, `slot "checks" is folded, but the template has no pages`)
}

// A question and its answer stay private and pages are shared whole, so one
// template can't hold both.
func TestTemplateWithPagesCannotAsk(t *testing.T) {
	d, _ := Builtin("options")
	d.Name = "review-book"
	d.Pages = []Page{{ID: "start", Title: "Start"}}
	for _, s := range d.Slots {
		d.Pages[0].Slots = append(d.Pages[0].Slots, s.Name)
	}
	def, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ParseDefinition(def)
	ke := kerr(t, err)
	mustContain(t, ke.Msg, "a template with pages can't ask a question")
	mustContain(t, ke.Fix, "cadenza ask")
}

// A saved template with pages has the limits of pages: 20,000 characters in
// a part, also when it is the only one, and 20 files in all.
func TestTemplateWithPagesKeepsTheirLimits(t *testing.T) {
	d := oneSlot(BlockText)
	d.Name, d.UseFor, d.Guide, d.Example = "book", "A book", "Fill it.", raw(`{"x": "hi"}`)
	d.Pages = []Page{{ID: "a", Title: "A", Slots: []string{"x"}}}
	d.Slots[0].Max = MaxDocumentChars
	def, _ := json.Marshal(d)
	_, err := ParseDefinition(def)
	mustContain(t, kerr(t, err).Msg, "allows at most 20000")
	d.Slots[0].Max = 0
	_, err = d.Validate(raw(`{"x": "`+strings.Repeat("a", MaxTextChars+1)+`"}`), Remote)
	mustContain(t, kerr(t, err).Msg, "the limit is 20000")

	files := Definition{Name: "files", Pages: []Page{{ID: "a", Title: "A"}}}
	data := map[string]json.RawMessage{}
	for i := range MaxPagedFiles + 1 {
		name := fmt.Sprintf("f%d", i)
		files.Slots = append(files.Slots, Slot{Name: name, Block: BlockFile})
		data[name] = raw(`{"file": ` + pdf + `}`)
	}
	filled, _ := json.Marshal(data)
	_, err = files.Validate(filled, Remote)
	mustContain(t, kerr(t, err).Msg, "21 files; the limit is 20 across all pages")
	files.Pages = nil
	if _, err := files.Validate(filled, Remote); err != nil {
		t.Errorf("a template without pages has no such limit: %v", err)
	}
}

// A template without pages draws as before: no map, no heading, links unchecked.
func TestTemplateWithoutPagesIsUnchanged(t *testing.T) {
	d := oneSlot(BlockText)
	out, err := d.Render(raw(`{"x": "See [there](#nowhere)."}`), linkRenderer{})
	if err != nil {
		t.Fatal(err)
	}
	if s := string(out); strings.Contains(s, `"pages"`) || strings.Contains(s, `"heading"`) || strings.Contains(s, `"folded"`) {
		t.Errorf("view changed: %s", s)
	}
}

func layoutView(t *testing.T) json.RawMessage {
	t.Helper()
	view, err := mustLayout(t, LayoutExample).Render(linkRenderer{})
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func TestRerenderKeepsPages(t *testing.T) {
	out, err := Rerender(layoutView(t), upperRenderer{})
	if err != nil {
		t.Fatal(err)
	}
	var v View
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Pages) != 2 || v.Pages[1].ID != "plan" || fmt.Sprint(v.Pages[1].Slots) != "[steps risks]" {
		t.Errorf("pages = %+v", v.Pages)
	}
	if s := v.Slots[2]; !s.Folded || s.Heading != "Risks" || s.Label != "Plan / Risks" {
		t.Errorf("slot = %+v", s)
	}
	if !strings.Contains(string(out), "<p>OLD LINKS MAY BREAK") {
		t.Errorf("the HTML must be made again here: %s", out)
	}
}

// A map from elsewhere that does not fit the slots is dropped; no slot is.
func TestRerenderDropsAMapThatDoesNotFit(t *testing.T) {
	good := string(layoutView(t))
	for name, edit := range map[string]func(string) string{
		"slot on no page": func(s string) string { return strings.Replace(s, `"slots":["steps","risks"]`, `"slots":["steps"]`, 1) },
		"slot twice": func(s string) string {
			return strings.Replace(s, `"slots":["steps","risks"]`, `"slots":["steps","risks","start_1"]`, 1)
		},
		"out of order": func(s string) string {
			return strings.Replace(s, `"slots":["steps","risks"]`, `"slots":["risks","steps"]`, 1)
		},
		"bad id":           func(s string) string { return strings.Replace(s, `"id":"plan"`, `"id":"../x"`, 1) },
		"title with a tab": func(s string) string { return strings.Replace(s, `"title":"Plan"`, `"title":"Pl\tan"`, 1) },
		"slots not a list": func(s string) string { return strings.Replace(s, `"slots":["steps","risks"]`, `"slots":"steps"`, 1) },
		"not a list":       func(s string) string { return strings.Replace(s, `"pages":[`, `"pages":5,"x":[`, 1) },
		"heading a number": func(s string) string { return strings.Replace(s, `"heading":"Steps"`, `"heading":5`, 1) },
		"folded a word":    func(s string) string { return strings.Replace(s, `"folded":true`, `"folded":"yes"`, 1) },
		"no title":         func(s string) string { return strings.Replace(s, `"title":"Plan"`, `"title":" "`, 1) },
	} {
		t.Run(name, func(t *testing.T) {
			in := edit(good)
			if in == good {
				t.Fatal("the edit changed nothing")
			}
			out, err := Rerender(raw(in), upperRenderer{})
			if err != nil {
				t.Fatal(err)
			}
			var v View
			if err := json.Unmarshal(out, &v); err != nil {
				t.Fatal(err)
			}
			if v.Pages != nil || len(v.Slots) != 3 || v.Slots[2].Folded || v.Slots[2].Heading != "" || v.Slots[2].Label != "Plan / Risks" {
				t.Errorf("want all three slots, unfolded, with no map: %s", out)
			}
		})
	}
}

// A slot of a block this server does not know leaves its page; the rest stays.
func TestRerenderTakesADroppedSlotOutOfItsPage(t *testing.T) {
	in := strings.Replace(string(layoutView(t)), `"name":"steps","block":"list"`, `"name":"steps","block":"hologram"`, 1)
	out, err := Rerender(raw(in), upperRenderer{})
	if err != nil {
		t.Fatal(err)
	}
	var v View
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Slots) != 2 || len(v.Pages) != 2 || fmt.Sprint(v.Pages[1].Slots) != "[risks]" {
		t.Errorf("view = %s", out)
	}
}

// What a server from before pages keeps: every slot with a label that names its page.
func TestViewReadByAnOlderServerKeepsEverySlot(t *testing.T) {
	type oldSlot struct {
		Name  string `json:"name"`
		Block Block  `json:"block"`
		Label string `json:"label"`
		Value any    `json:"value"`
	}
	var old struct {
		Template string    `json:"template"`
		Slots    []oldSlot `json:"slots"`
	}
	if err := json.Unmarshal(layoutView(t), &old); err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, s := range old.Slots {
		if !s.Block.Valid() || s.Value == nil {
			t.Errorf("slot %q is lost on an older server", s.Name)
		}
		labels = append(labels, s.Label)
	}
	if got := strings.Join(labels, "|"); got != "Review|Plan / Steps|Plan / Risks" {
		t.Errorf("labels = %s", got)
	}
}

func TestWithoutHTMLKeepsPages(t *testing.T) {
	out, err := WithoutHTML(layoutView(t))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(out); strings.Contains(s, `"html"`) || !strings.Contains(s, `"pages"`) || !strings.Contains(s, `"folded":true`) {
		t.Errorf("view = %s", s)
	}
}

func TestInnerLinks(t *testing.T) {
	got := innerLinks(`<p><a href="#a">x</a> <code>&lt;a href=&quot;#no&quot;&gt;</code> <a href="https://e.org/#x">y</a> <a href="#b/c&amp;d">z</a></p>`)
	if fmt.Sprint(got) != "[#a #b/c&d]" {
		t.Errorf("innerLinks = %v", got)
	}
}
