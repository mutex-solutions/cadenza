package catalog_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A block stored before a limit came (more than 300 places, a label over 200
// letters, more than 100 choices) is still the person's block: it shows in
// Templates, it can be opened and removed there, and a page made with it
// can still be edited.
func TestBlockOverANewLimitStillShowsAndItsPagesAreEdited(t *testing.T) {
	choices, _ := json.Marshal(strings.Split(strings.Repeat("a,", 150)+"a", ","))
	for name, def := range map[string]string{
		"inside every limit (the test's own check: this one passes)": `{"name":"old-wide","use_for":"A wide table","fields":[{"name":"title","type":"text"}],"html":"` + strings.Repeat("<td>{{title}}</td>", 300) + `","sample":{"title":"One"}}`,
		"301 places":            `{"name":"old-wide","use_for":"A wide table","fields":[{"name":"title","type":"text"}],"html":"` + strings.Repeat("<td>{{title}}</td>", 301) + `","sample":{"title":"One"}}`,
		"a label of 300 letter": `{"name":"old-wide","use_for":"A wide table","fields":[{"name":"title","type":"text","label":"` + strings.Repeat("a", 300) + `"}],"html":"<b>{{title}}</b>","sample":{"title":"One"}}`,
		"151 choices":           `{"name":"old-wide","use_for":"A wide table","fields":[{"name":"title","type":"text"},{"name":"kind","type":"choice","choices":` + string(choices) + `}],"html":"<b>{{title}}</b>","sample":{"title":"One"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			st, err := sqlite.OpenWrapped(context.Background(), ":memory:", migrated.Driver, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { st.Close() })
			s := catalog.NewService(st.Catalog(), upper{}, kernel.NewFakeClock(time.Now()))
			err = st.Catalog().Change(ctx, "o_1", func(w catalogdomain.Writer) error {
				if err := w.CreateBlock(ctx, &catalogdomain.Stored{Owner: "o_1", Name: "old-wide", Version: 1, Source: "pasted", CreatedAt: time.Now(), Definition: json.RawMessage(def)}); err != nil {
					return err
				}
				return w.PutHead(ctx, "o_1", catalogdomain.Head{Kind: "block", Name: "old-wide", Use: 1, Created: 1})
			})
			if err != nil {
				t.Fatal(err)
			}
			all, err := s.Browse(ctx, "o_1", catalog.Query{})
			shown := false
			for _, e := range all.Items {
				shown = shown || e.Name == "old-wide"
			}
			if err != nil || !shown {
				t.Errorf("the block is not in the person's Templates list (%v): they cannot see it, open it or remove it there", err)
			}
			if _, err := s.Item(ctx, "o_1", "block", "old-wide"); err != nil {
				t.Errorf("opening the block: %v", err)
			}
			// The page made with it, as it is stored: the filled file names the block and its version.
			view, _ := json.Marshal(map[string]any{"template": "old-wide", "version": 1, "slots": []any{map[string]any{"name": "value", "block": "webpage", "label": "",
				"value": map[string]any{"file": map[string]any{"name": "old-wide-1.block.html", "type": "text/html", "size": 10, "sha256": strings.Repeat("a", 64),
					"block": map[string]any{"name": "old-wide", "version": 1, "data": map[string]any{"title": "One"}}}}}}})
			if _, err := s.Refill(ctx, "o_1", library.Attachment{Template: "old-wide", Version: 1, View: view}, json.RawMessage(`{"title":"Two"}`)); err != nil {
				t.Errorf("the person's edit of a page made with the block: %v", err)
			}
			// The name stays taken while nobody sees the block.
			small := `{"name":"old-wide","fields":[{"name":"title","type":"text"}],"html":"<b>{{title}}</b>","sample":{}}`
			check := s.CheckPaste(ctx, "o_1", small, "", nil)
			t.Logf("a paste under the same name: version %d, warnings %q, problems %q", check.Entry.Version, check.Warnings, check.Problems)
			if err := s.Change(ctx, "o_1", "block", "old-wide", "delete", 0); err != nil {
				t.Errorf("removing the block: %v", err)
			}
		})
	}
}
