package catalog_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
)

const (
	unevenTemplate = `{"name":"uneven","use_for":"Mondays\n\nand more","guide":"Fill it \u001b[31m","slots":[{"name":"summary","block":"text","required":true,"label":"Title\n\nmore","hint":"one\u202etwo"}],"example":{"summary":"x"}}`
	unevenBlock    = `{"name":"uneven-card","use_for":"Mondays\n\nand more","fields":[{"name":"day","type":"text","label":"Day\n\nmore"}],"html":"<b>{{day}}</b>","sample":{"day":"Monday"}}`
)

func TestNewTextsMustBeClean(t *testing.T) {
	s := newService(t)
	for _, def := range []string{unevenTemplate, unevenBlock} {
		if c := s.CheckPaste(ctx, "o_1", def, "", nil); len(c.Problems) == 0 {
			t.Errorf("the check takes %s", def)
		}
		for _, source := range []string{catalogdomain.SourceAgent, "pasted"} {
			if _, err := s.Make(ctx, "o_1", source, json.RawMessage(def)); !kernel.Is(err, kernel.KindInvalid) {
				t.Errorf("%s saves %s: %v", source, def, err)
			}
		}
	}
}

// withSavedTexts is a catalog with two versions of a template and a block from
// before their texts were checked.
func withSavedTexts(t *testing.T) *catalog.Service {
	t.Helper()
	repo := testRepo(t)
	err := repo.Change(ctx, "o_1", func(w catalogdomain.Writer) error {
		for _, version := range []int{1, 2} {
			row := catalogdomain.Stored{Owner: "o_1", Name: "uneven", Version: version, Source: "pasted", CreatedAt: time.Now(), Definition: json.RawMessage(unevenTemplate)}
			block := row
			block.Name, block.Definition = "uneven-card", json.RawMessage(unevenBlock)
			if err := errors.Join(w.CreateTemplate(ctx, &row), w.CreateBlock(ctx, &block)); err != nil {
				return err
			}
		}
		return errors.Join(w.PutHead(ctx, "o_1", catalogdomain.Head{Kind: "template", Name: "uneven", Use: 2, Created: 1}),
			w.PutHead(ctx, "o_1", catalogdomain.Head{Kind: "block", Name: "uneven-card", Use: 2, Created: 1}))
	})
	if err != nil {
		t.Fatal(err)
	}
	return newServiceOver(repo)
}

func wantClean(t *testing.T, where string, v any) {
	t.Helper()
	raw, _ := json.Marshal(v)
	for _, bad := range []string{`\n`, `\u001b`, `\u202e`, "\u202e"} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("%s has %q: %s", where, bad, raw)
		}
	}
}

func TestSavedTextsAreListedClean(t *testing.T) {
	list, err := withSavedTexts(t).List(ctx, "o_1")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, it := range list.Templates {
		found[it.Name] = it.UseFor
	}
	if found["uneven"] != "Mondays and more" || found["uneven-card"] != "Mondays and more" {
		t.Errorf("the list says %q and %q", found["uneven"], found["uneven-card"])
	}
}

// Every place that opens one shows it clean, and what it shows can be saved.
func TestSavedTextsOpenCleanAndSaveAgain(t *testing.T) {
	s := withSavedTexts(t)
	for kind, name := range map[string]string{"template": "uneven", "block": "uneven-card"} {
		info, err := s.Get(ctx, "o_1", name)
		if err != nil {
			t.Fatal(err)
		}
		wantClean(t, "an agent's "+kind, info)
		it, err := s.ItemWithVersion(ctx, "o_1", kind, name, 1)
		if err != nil || it.Definition == nil || it.Versions[1].Definition == nil {
			t.Fatalf("%+v %v", it, err)
		}
		wantClean(t, "the page of a "+kind, []any{it.Entry.UseFor, it.Definition, it.Versions})
		if _, err := s.Make(ctx, "o_1", "pasted", it.Definition); err != nil {
			t.Errorf("the %s can't be saved again: %v", kind, err)
		}
	}
}

func TestSavedTextsStillFillPages(t *testing.T) {
	s := withSavedTexts(t)
	for name, data := range map[string]string{"uneven": `{"summary":"Done"}`, "uneven-card": `{"day":"Friday"}`} {
		page, err := s.Check(ctx, "o_1", name, 0, json.RawMessage(data))
		if err != nil {
			t.Fatal(err)
		}
		if name == "uneven" {
			wantClean(t, "a page made with it", page.View)
		}
	}
}
