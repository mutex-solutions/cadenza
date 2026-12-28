package catalog_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
)

const (
	weekReport = `{"name":"bao-cao-tuan","use_for":"Mỗi tuần","guide":"Fill it.","slots":[{"name":"summary","block":"text","required":true}],"example":{"summary":"Xong"}}`
	weekCard   = `{"name":"the-tuan","fields":[{"name":"day","type":"text"}],"html":"<b>{{day}}</b>","sample":{"day":"Monday"}}`
)

// with is a definition with a title (as JSON) and another use_for.
func with(def, title, useFor string) json.RawMessage {
	var m map[string]json.RawMessage
	_ = json.Unmarshal([]byte(def), &m)
	if title != "" {
		m["title"] = json.RawMessage(title)
	}
	m["use_for"], _ = json.Marshal(useFor)
	out, _ := json.Marshal(m)
	return out
}

func save(t *testing.T, s *catalog.Service, source string, def json.RawMessage) catalog.MakeTemplateOutput {
	t.Helper()
	out, err := s.Make(ctx, "o_1", source, def)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func titleNow(t *testing.T, s *catalog.Service, kind, name string) string {
	t.Helper()
	it, err := s.Item(ctx, "o_1", kind, name)
	if err != nil {
		t.Fatal(err)
	}
	return it.Entry.Title
}

func TestATitleStandsBesideTheName(t *testing.T) {
	for kind, def := range map[string]string{"template": weekReport, "block": weekCard} {
		t.Run(kind, func(t *testing.T) {
			s := newService(t)
			name := save(t, s, catalogdomain.SourceAgent, with(def, `"  Báo cáo tuần "`, "a")).Name
			if got := titleNow(t, s, kind, name); got != "Báo cáo tuần" {
				t.Fatalf("title %q", got)
			}
			list, _ := s.List(ctx, "o_1")
			if last := list.Templates[len(list.Templates)-1]; last.Name != name || last.Title != "Báo cáo tuần" {
				t.Errorf("agents' list: %+v", last)
			}
			for _, q := range []string{"báo cáo", "bao cao", "BÁO", "tuần cáo", name} {
				found, _ := s.Browse(ctx, "o_1", catalog.Query{Q: q})
				if len(found.Items) != 1 || found.Items[0].Title != "Báo cáo tuần" {
					t.Errorf("%q finds %d", q, len(found.Items))
				}
			}
		})
	}
}

// A CLI before v0.3.17 refuses a definition with a field it doesn't know.
func TestAgentsReadTheTitleBesideTheDefinition(t *testing.T) {
	s := newService(t)
	for _, def := range []string{weekReport, weekCard} {
		name := save(t, s, catalogdomain.SourceAgent, with(def, `"Báo cáo"`, "a")).Name
		info, err := s.Get(ctx, "o_1", name)
		if err != nil {
			t.Fatal(err)
		}
		if info.Title != "Báo cáo" || strings.Contains(string(info.Definition), `"title"`) {
			t.Errorf("%s: title %q, definition %s", name, info.Title, info.Definition)
		}
	}
}

func TestATitleBelongsToItsVersion(t *testing.T) {
	for kind, def := range map[string]string{"template": weekReport, "block": weekCard} {
		t.Run(kind, func(t *testing.T) {
			s := newService(t)
			name := save(t, s, "pasted", with(def, `"Một"`, "a")).Name
			save(t, s, "pasted", with(def, `"Hai"`, "a"))
			if got := titleNow(t, s, kind, name); got != "Hai" {
				t.Fatalf("after a new version %q", got)
			}
			if err := s.Change(ctx, "o_1", kind, name, "use", 1); err != nil {
				t.Fatal(err)
			}
			if got := titleNow(t, s, kind, name); got != "Một" {
				t.Fatalf("after going back %q", got)
			}
		})
	}
}

// Old CLIs and apps, and agents that change something else, don't send it.
func TestADefinitionThatSaysNoTitleKeepsTheOneInUse(t *testing.T) {
	for kind, def := range map[string]string{"template": weekReport, "block": weekCard} {
		t.Run(kind, func(t *testing.T) {
			s := newService(t)
			name := save(t, s, "pasted", with(def, `"Báo cáo"`, "a")).Name
			if again := save(t, s, "agent", with(def, "", "a")); again.Version != 1 || again.Waits {
				t.Errorf("the same without its title is a new version: %+v", again)
			}
			out := save(t, s, "agent", with(def, "", "b"))
			if again := save(t, s, "agent", with(def, "", "b")); again != out {
				t.Errorf("a try again gives %+v, not %+v", again, out)
			}
			if err := s.Change(ctx, "o_1", kind, name, "use", out.Version); err != nil {
				t.Fatal(err)
			}
			if got := titleNow(t, s, kind, name); got != "Báo cáo" {
				t.Errorf("a change took the title away: %q", got)
			}
			none := ""
			if _, err := s.Save(ctx, "o_1", "pasted", with(def, `"Another"`, "b"), "", &none); err != nil {
				t.Fatal(err)
			}
			if got := titleNow(t, s, kind, name); got != "" {
				t.Errorf("an empty title leaves %q", got)
			}
			if err := s.Change(ctx, "o_1", kind, name, "delete", 0); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAWrongTitleIsRefused(t *testing.T) {
	s := newService(t)
	for _, title := range []string{`"` + strings.Repeat("ế", 81) + `"`, `"a\nb"`, `"a\u202eb"`, `"a\u200fb"`, `"\u0007"`, `"a\u200bb"`, `"\u3164"`, `"a\udb40\udc41"`, `5`, `["a"]`} {
		for _, def := range []string{weekReport, weekCard} {
			if out, err := s.Make(ctx, "o_1", "agent", with(def, title, "a")); err == nil {
				t.Errorf("%s is taken: %+v", title, out)
			}
		}
	}
}

func TestTwoTemplatesMayHaveOneTitle(t *testing.T) {
	s := newService(t)
	title := "Báo cáo"
	for _, name := range []string{"bao-cao", "bao-cao-hai"} {
		if _, err := s.Save(ctx, "o_1", "pasted", with(weekReport, "", "a"), name, &title); err != nil {
			t.Fatal(err)
		}
		if got := titleNow(t, s, "template", name); got != title {
			t.Errorf("%s is called %q", name, got)
		}
	}
}

func TestACheckNamesWhatItReplacesByItsTitle(t *testing.T) {
	s := newService(t)
	save(t, s, "pasted", with(weekReport, `"Báo cáo"`, "a"))
	if first := s.CheckPaste(ctx, "o_1", weekCard, "", nil); first.Exists {
		t.Error("a new block is said to be there already")
	}
	c := s.CheckPaste(ctx, "o_1", string(with(weekReport, "", "b")), "", nil)
	if len(c.Warnings) != 1 || c.Warnings[0] != "Replaces your template “Báo cáo” (bao-cao-tuan) with version 2" || c.Entry.Title != "Báo cáo" || !c.Exists {
		t.Fatalf("%q, title %q", c.Warnings, c.Entry.Title)
	}
}

// A page says what its template was called when it was made: that travels
// with copies and exports, to people who don't have the template.
func TestAPageKeepsTheTitleItWasMadeWith(t *testing.T) {
	s := newService(t)
	save(t, s, "pasted", with(weekReport, `"Báo cáo tuần"`, "a"))
	save(t, s, "pasted", with(weekCard, `"Thẻ tuần"`, "a"))
	page, err := s.Check(ctx, "o_1", "bao-cao-tuan", 0, json.RawMessage(`{"summary":"Xong"}`))
	if err != nil {
		t.Fatal(err)
	}
	card, err := s.Check(ctx, "o_1", "the-tuan", 0, json.RawMessage(`{"day":"Hai"}`))
	if err != nil {
		t.Fatal(err)
	}
	if a, b := template.ViewTitle(page.View), template.ViewTitle(card.View); a != "Báo cáo tuần" || b != "Thẻ tuần" {
		t.Errorf("pages say %q and %q", a, b)
	}
	if use := card.Files[0].Block; use.Title != "Thẻ tuần" || card.Files[0].ForViewer().Block.Title != "Thẻ tuần" {
		t.Errorf("the block says %+v", use)
	}
	save(t, s, "pasted", with(weekCard, `"Khác"`, "a"))
	names := with(`{"name":"both","guide":"g","slots":[{"name":"card","block":"the-tuan","required":true}],"example":{"card":{"day":"x"}}}`, "", "a")
	save(t, s, "pasted", names)
	it, err := s.Item(ctx, "o_1", "template", "both")
	if err != nil || it.Titles["the-tuan"] != "Khác" {
		t.Errorf("a template's blocks are called %v, %v", it.Titles, err)
	}
}

// A title saved before today's rule about signs nobody sees: what has it still
// opens, lists and is used, and reads without the signs.
func TestAStoredTitleStaysReadable(t *testing.T) {
	for kind, def := range map[string]string{"template": weekReport, "block": weekCard} {
		for stored, want := range map[string]string{`"Báo\u200b cáo\udb40\udc41"`: "Báo cáo", `"\u3164"`: ""} {
			repo := testRepo(t)
			s := catalog.NewService(repo, upper{}, kernel.NewFakeClock(time.Now()))
			raw := with(def, stored, "a")
			var named struct{ Name string }
			_ = json.Unmarshal(raw, &named)
			err := repo.Change(ctx, "o_1", func(w catalogdomain.Writer) error {
				row := &catalogdomain.Stored{Owner: "o_1", Name: named.Name, Version: 1, Definition: raw, Source: catalogdomain.SourceAgent, CreatedAt: time.Now()}
				create := w.CreateTemplate
				if kind == "block" {
					create = w.CreateBlock
				}
				if err := create(ctx, row); err != nil {
					return err
				}
				return w.PutHead(ctx, "o_1", catalogdomain.Head{Kind: kind, Name: named.Name, Use: 1, Created: 1})
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := titleNow(t, s, kind, named.Name); got != want {
				t.Errorf("%s: %s reads %q, want %q", kind, stored, got, want)
			}
			all, err := s.Browse(ctx, "o_1", catalog.Query{})
			if err != nil || !slices.ContainsFunc(all.Items, func(e catalog.Entry) bool { return e.Name == named.Name && e.Title == want }) {
				t.Errorf("%s: %s is not listed as %q (%v)", kind, stored, want, err)
			}
			if kind == "template" {
				if _, err := s.Check(ctx, "o_1", named.Name, 0, json.RawMessage(`{"summary":"Xong"}`)); err != nil {
					t.Errorf("a page of it: %v", err)
				}
			}
		}
	}
}
