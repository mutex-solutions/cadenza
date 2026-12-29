package template

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// linkRenderer is a fake Renderer that draws Markdown links as the real one does.
type linkRenderer struct{}

var mdLink = regexp.MustCompile(`\[([^\]]*)\]\(([^)]*)\)`)

func (linkRenderer) Render(md string) string {
	return "<p>" + mdLink.ReplaceAllString(md, `<a href="$2">$1</a>`) + "</p>"
}

func mustLayout(t *testing.T, data string) Layout {
	t.Helper()
	l, err := ParseLayout(raw(data))
	if err != nil {
		t.Fatalf("ParseLayout: %v", err)
	}
	return l
}

func renderLayout(t *testing.T, data string) View {
	t.Helper()
	l := mustLayout(t, data)
	if _, err := l.Validate(Remote); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	out, err := l.Render(linkRenderer{})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	var v View
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestLayoutExamplePostsAsItIs(t *testing.T) {
	l := mustLayout(t, LayoutExample)
	if _, err := l.Validate(Local); err != nil {
		t.Fatalf("the example must validate before upload: %v", err)
	}
	v := renderLayout(t, LayoutExample)
	if v.Template != LayoutName || v.Version != LayoutVersion {
		t.Errorf("view is %q v%d", v.Template, v.Version)
	}
	want := []Page{{ID: "start", Title: "Review", Slots: []string{"start_1"}}, {ID: "plan", Title: "Plan", Slots: []string{"steps", "risks"}}}
	if fmt.Sprint(v.Pages) != fmt.Sprint(want) {
		t.Errorf("pages = %v, want %v", v.Pages, want)
	}
	if len(v.Slots) != 3 {
		t.Fatalf("slots = %d, want 3 in one flat list", len(v.Slots))
	}
	if s := v.Slots[0]; s.Label != "Review" || s.Heading != "" || s.Folded {
		t.Errorf("a part with no label: label %q heading %q folded %v", s.Label, s.Heading, s.Folded)
	}
	if s := v.Slots[2]; s.Label != "Plan / Risks" || s.Heading != "Risks" || !s.Folded {
		t.Errorf("a folded part: label %q heading %q folded %v", s.Label, s.Heading, s.Folded)
	}
}

func TestLayoutRefusesALinkToNothing(t *testing.T) {
	l := mustLayout(t, `{"$pages": [
	  {"id": "start", "title": "Start", "blocks": [{"name": "intro", "block": "text", "value": "See [rules](#sharing/rule) and [web](https://example.org/#x)."}]},
	  {"id": "sharing", "title": "Sharing", "blocks": [{"name": "rules", "block": "list", "value": ["Back to [start](#start/intro)"]}]}]}`)
	_, err := l.Render(linkRenderer{})
	ke := kerr(t, err)
	mustContain(t, ke.Msg, `page "start", block "intro": link "#sharing/rule" points to nothing in this post`)
	mustContain(t, ke.Fix, "#start, #start/intro, #sharing, #sharing/rules")
	if strings.Contains(ke.Msg, "example.org") || strings.Contains(ke.Msg, "#start/intro") {
		t.Errorf("only the broken inner link is a problem: %s", ke.Msg)
	}
}

func TestBrokenLinkListsAllFortyTargets(t *testing.T) {
	data := manyPages(20, 1, `{"block":"text","value":"intro"}`)
	l := mustLayout(t, strings.Replace(data, "intro", "[missing](#gone)", 1))
	_, err := l.Render(linkRenderer{})
	fix := kerr(t, err).Fix
	if !strings.Contains(fix, "#p19/") || strings.Contains(fix, "…") {
		t.Errorf("expected a complete list: %s", fix)
	}
}

func TestLayoutProblems(t *testing.T) {
	page := func(id, blocks string) string {
		return fmt.Sprintf(`{"id": %q, "title": "T", "blocks": [%s]}`, id, blocks)
	}
	text := `{"block": "text", "value": "x"}`
	for _, tc := range []struct{ name, data, msg, fix string }{
		{"same page id", `{"$pages": [` + page("plan", text) + "," + page("plan", text) + `]}`, `page id "plan" is used twice`, "its own id"},
		{"bad page id", `{"$pages": [` + page("Plan!", text) + `]}`, `page 1 has id "Plan!", which is not allowed`, "lowercase"},
		{"no title", `{"$pages": [{"id": "a", "blocks": [` + text + `]}]}`, "page 1 needs a title", `"title"`},
		{"title on two lines", `{"$pages": [{"id": "a", "title": "A\nB", "blocks": [` + text + `]}]}`, "page 1 needs a title", `"title"`},
		{"same block name", `{"$pages": [` + page("a", `{"name": "steps", "block": "text", "value": "x"}`) + "," + page("b", `{"name": "steps", "block": "text", "value": "x"}`) + `]}`,
			`block name "steps" is used on page "a" and page "b"`, "unique in the whole post"},
		{"bad block name", `{"$pages": [` + page("a", `{"name": "My-Steps", "block": "text", "value": "x"}`) + `]}`, "has a name that is not allowed", "underscores"},
		{"unknown block", `{"$pages": [` + page("plan", text+`, {"block": "paragraph", "value": "x"}`) + `]}`, `page "plan", block 2 has unknown block "paragraph"`, "use one of: text, callout"},
		{"wrong value", `{"$pages": [` + page("plan", `{"name": "steps", "block": "list", "value": "x"}`) + `]}`, `page "plan", block "steps" needs a list`, `["First point"`},
		{"no value", `{"$pages": [` + page("plan", `{"block": "list"}`) + `]}`, `page "plan", block 1 has no value`, `"value"`},
		{"folded without label", `{"$pages": [` + page("plan", `{"name": "checks", "block": "text", "folded": true, "value": "x"}`) + `]}`,
			`page "plan", block "checks" is folded but has no label`, `"label"`},
		{"unknown block field", `{"$pages": [` + page("plan", `{"block": "text", "value": "x", "style": "big"}`) + `]}`, `unknown field "style"`, "use only"},
		{"unknown page field", `{"$pages": [{"id": "a", "title": "A", "pages": [], "blocks": [` + text + `]}]}`, `unknown field "pages"`, "use only"},
		{"other key", `{"$pages": [` + page("a", text) + `], "summary": "x"}`, `"$pages" is the only key a post without a template takes; got "summary"`, "cadenza post --help"},
		{"no pages", `{"$pages": []}`, `"$pages" must be a list of pages`, "cadenza post --help"},
		{"no blocks", `{"$pages": [{"id": "a", "title": "A", "blocks": []}]}`, `page "a" has no blocks`, `"blocks"`},
		{"long text", `{"$pages": [` + page("a", `{"block": "text", "value": "`+strings.Repeat("x", MaxTextChars+1)+`"}`) + `]}`, "20000", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, err := ParseLayout(raw(tc.data))
			if err == nil {
				_, err = l.Validate(Local)
			}
			ke := kerr(t, err)
			mustContain(t, ke.Msg, tc.msg)
			mustContain(t, ke.Fix, tc.fix)
		})
	}
}

// manyPages builds a layout of pages × blocks text blocks.
func manyPages(pages, blocks int, value string) string {
	var ps []string
	for i := range pages {
		var bs []string
		for range blocks {
			bs = append(bs, value)
		}
		ps = append(ps, fmt.Sprintf(`{"id": "p%d", "title": "Page %d", "blocks": [%s]}`, i, i, strings.Join(bs, ",")))
	}
	return `{"$pages": [` + strings.Join(ps, ",") + `]}`
}

func TestLayoutLimits(t *testing.T) {
	text := `{"block": "text", "value": "x"}`
	file := `{"block": "file", "value": {"file": "a.pdf"}}`
	for _, tc := range []struct {
		name, data string
		msg        string // "" = allowed
	}{
		{"40 character name", manyPages(1, 1, `{"name":"`+strings.Repeat("a", 40)+`","block":"text","value":"x"}`), ""},
		{"64 pages", manyPages(64, 1, text), ""},
		{"65 pages", manyPages(65, 1, text), "65 pages; the limit is 64"},
		{"30 blocks on a page", manyPages(1, 30, text), ""},
		{"31 blocks on a page", manyPages(1, 31, text), `page "p0" has 31 blocks; the limit is 30`},
		{"96 blocks", manyPages(4, 24, text), ""},
		{"97 blocks", manyPages(4, 24, text)[:len(manyPages(4, 24, text))-2] + `,{"id": "last", "title": "L", "blocks": [` + text + `]}]}`, "97 blocks; the limit is 96 across all pages"},
		{"20 files", manyPages(2, 10, file), ""},
		{"21 files", manyPages(3, 7, file), "21 files; the limit is 20 across all pages"},
		{"too big", manyPages(20, 1, `{"block": "text", "value": "`+strings.Repeat("é", 7000)+`"}`), "the limit is 256 KB"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, err := ParseLayout(raw(tc.data))
			if err == nil {
				_, err = l.Validate(Local)
			}
			if tc.msg == "" {
				if err != nil {
					t.Fatalf("must be allowed: %v", err)
				}
				return
			}
			mustContain(t, kerr(t, err).Msg, tc.msg)
		})
	}
}

// A layout of one text block keeps the limit of a part: it is not a document.
func TestLayoutOfOneTextKeepsThePartLimit(t *testing.T) {
	l := mustLayout(t, `{"$pages": [{"id": "a", "title": "A", "blocks": [{"block": "text", "value": "`+strings.Repeat("x", MaxTextChars+1)+`"}]}]}`)
	if _, err := l.Validate(Local); err == nil {
		t.Fatal("20,001 characters in one part must be refused")
	}
}

// A name the server makes is one an agent could give, and never one that is
// used elsewhere in the post, also further on.
func TestLayoutNamesItsBlocks(t *testing.T) {
	long, text := strings.Repeat("a", 40), `{"block": "text", "value": "x"}`
	page := func(id string, blocks ...string) string {
		return fmt.Sprintf(`{"id": %q, "title": "T", "blocks": [%s]}`, id, strings.Join(blocks, ","))
	}
	named := func(name string) string { return fmt.Sprintf(`{"name": %q, "block": "text", "value": "y"}`, name) }
	for _, tc := range []struct{ name, pages, want string }{
		{"place on the page", page("plan", named("steps"), text), "steps plan_2"},
		{"dashes", page("link-rules", text), "link_rules_1"},
		{"a long id", page(long, text), long[:38] + "_1"},
		{"two ids that read the same", page("a-b", text) + "," + page("a_b", text), "a_b_1 a_b_1_2"},
		{"two long ids", page(long[:39]+"b", text) + "," + page(long[:39]+"c", text), long[:38] + "_1 " + long[:36] + "_1_2"},
		{"a name given later", page("a", text, named("a_1")) + "," + page("b", named("a_1_2")), "a_1_3 a_1 a_1_2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, s := range renderLayout(t, `{"$pages": [`+tc.pages+`]}`).Slots {
				got = append(got, s.Name)
				if len(s.Name) > 40 || !slotNameRE.MatchString(s.Name) {
					t.Errorf("an agent may not use the name %q", s.Name)
				}
			}
			if strings.Join(got, " ") != tc.want {
				t.Errorf("names = %v, want %s", got, tc.want)
			}
		})
	}
}

// A field that is not text is refused, never dropped without a word.
func TestLayoutRefusesFieldsOfTheWrongType(t *testing.T) {
	for _, tc := range []struct{ page, block, msg string }{
		{`"group": 1,`, ``, `page 1 field "group" must be a string`},
		{``, `"label": 2026,`, `page "a", block 1 field "label" must be a string`},
		{``, `"name": ["steps"],`, `page "a", block 1 field "name" must be a string`},
	} {
		_, err := ParseLayout(raw(fmt.Sprintf(`{"$pages": [{"id": "a", "title": "A", %s "blocks": [{%s "block": "text", "value": "x"}]}]}`, tc.page, tc.block)))
		mustContain(t, kerr(t, err).Msg, tc.msg)
	}
}

const layoutWithFiles = `{"$pages": [{"id": "a", "title": "A", "blocks": [
	  {"name": "shot", "block": "image", "value": {"file": "./a.png"}},
	  {"name": "chart", "block": "chart", "value": {"mark": "bar", "data": {"values": [{"file": "./a.png"}]}}}]}]}`

func TestLayoutLocalPaths(t *testing.T) {
	data := layoutWithFiles
	res, err := mustLayout(t, data).Validate(Local)
	if err != nil || len(res.Paths) != 1 || res.Paths[0].Path != "./a.png" || res.Paths[0].Want != media.KindImage {
		t.Fatalf("paths = %+v, %v", res.Paths, err)
	}
}

func TestLayoutFiles(t *testing.T) {
	data := layoutWithFiles
	stored := media.FileRef{SHA256: sha, Size: 1000, Type: media.TypeWebP, Name: "a.webp"}
	out, err := ReplaceLayoutPaths(raw(data), map[string]media.FileRef{"./a.png": stored})
	if err != nil {
		t.Fatal(err)
	}
	if !IsLayout(out) || strings.Count(string(out), sha) != 1 || strings.Count(string(out), `"./a.png"`) != 1 {
		t.Fatalf("only the image's path becomes a stored file; a chart's rows are left alone: %s", out)
	}
	l := mustLayout(t, string(out))
	res, err := l.Validate(Remote)
	if err != nil || len(res.Refs) != 1 {
		t.Fatalf("refs = %+v, %v", res.Refs, err)
	}
	view, err := l.Render(linkRenderer{})
	if err != nil {
		t.Fatal(err)
	}
	if got := DataFiles(view, out); len(got) != 1 || got[0].SHA256 != sha {
		t.Errorf("DataFiles of a layout = %+v", got)
	}
	if got := ViewFiles(view); len(got) != 1 || got[0].SHA256 != sha {
		t.Errorf("ViewFiles of a layout = %+v", got)
	}
}

func TestIsLayout(t *testing.T) {
	for data, want := range map[string]bool{`{"$pages": []}`: true, `{"summary": "x"}`: false, `[]`: false, `{"a": {"$pages": 1}}`: false} {
		if IsLayout(raw(data)) != want {
			t.Errorf("IsLayout(%s) != %v", data, want)
		}
	}
}

func TestViewTextNamesPages(t *testing.T) {
	l := mustLayout(t, LayoutExample)
	view, err := l.Render(linkRenderer{})
	if err != nil {
		t.Fatal(err)
	}
	got := ViewText(view)
	want := "# Review\n\nTwo changes. Start with the [plan](#plan) or go to the [risks](#plan/risks).\n\n# Plan\n\nSteps\nMove the promo field\nCheck both apps\n\nRisks\nOld links may break. Back to the [start](#start).\n"
	if got != want {
		t.Errorf("ViewText =\n%q\nwant\n%q", got, want)
	}
}
