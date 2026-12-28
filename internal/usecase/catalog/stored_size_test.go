package catalog_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// What is stored is read under the same limit it was taken under.
func TestATemplateOfSignsIsStoredAsLongAsItWasSent(t *testing.T) {
	var cells []string
	for range 240 {
		cells = append(cells, `["`+strings.Repeat("<>&", 330)+`"]`)
	}
	def := `{"name":"signs","use_for":"x","guide":"x","slots":[{"name":"t","block":"table","required":true}],"example":{"t":{"columns":["a"],"rows":[` + strings.Join(cells, ",") + `]}}}`
	if len(def) > template.MaxDataBytes || len(def) < template.MaxDataBytes*9/10 {
		t.Fatal(len(def))
	}
	repo := testRepo(t)
	s := newServiceOver(repo)
	title := "Signs"
	for name, save := range map[string]func() error{
		"signs": func() error { _, err := s.Make(ctx, "o_1", "agent", json.RawMessage(def)); return err },
		"other": func() error { _, err := s.Save(ctx, "o_1", "owner", json.RawMessage(def), "other", &title); return err },
	} {
		if err := save(); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		row, err := repo.GetTemplate(ctx, "o_1", name, 1)
		if err != nil || len(row.Definition) > template.MaxDataBytes {
			t.Errorf("%s: stored %d bytes of %d, %v", name, len(row.Definition), len(def), err)
		}
		if _, err := s.Get(ctx, "o_1", name); err != nil {
			t.Errorf("%s can't be opened: %v", name, err)
		}
	}
}

// Labels are filled in on save, so a template just under the limit can pass
// it. It is refused, not stored for nobody to open.
func TestATemplateThatGrowsPastTheLimitIsRefused(t *testing.T) {
	var slots []string
	for i := range 30 {
		slots = append(slots, fmt.Sprintf(`{"name":"%s%d","block":"text","required":true}`, strings.Repeat("a", 38), i+10))
	}
	head := `{"name":"grows","use_for":"x","guide":"x","slots":[` + strings.Join(slots, ",") + `],"example":{`
	var values []string
	left := template.MaxDataBytes - len(head) - 30*47 - 10
	for i := range 30 {
		values = append(values, fmt.Sprintf(`"%s%d":"%s"`, strings.Repeat("a", 38), i+10, strings.Repeat("x", left/30)))
	}
	def := head + strings.Join(values, ",") + `}}`
	if len(def) > template.MaxDataBytes {
		t.Fatal(len(def))
	}
	s := newService(t)
	if _, err := s.Make(ctx, "o_1", "agent", json.RawMessage(def)); !kernel.Is(err, kernel.KindInvalid) {
		_, get := s.Get(ctx, "o_1", "grows")
		t.Errorf("saved %d bytes: %v; opening it: %v", len(def), err, get)
	}
}
