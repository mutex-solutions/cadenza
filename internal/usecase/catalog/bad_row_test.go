package catalog_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
)

// One stored row that today's rules refuse (from an imported account, or
// written before a rule was tightened) or a choice that names a version
// that is gone must not empty the lists: the agent's `templates` and the
// person's Templates screen still show everything else.
func TestOneBadRowDoesNotEmptyTheLists(t *testing.T) {
	for name, bad := range map[string]func(w catalogdomain.Writer) error{
		"a block today's rules refuse": func(w catalogdomain.Writer) error {
			if err := w.CreateBlock(ctx, &catalogdomain.Stored{Owner: "o_1", Name: "old-block", Version: 1, Source: "pasted", CreatedAt: time.Now(),
				Definition: json.RawMessage(`{"name":"old-block","fields":[{"name":"title","type":"text"}],"html":"<b style='{{title}}'>x</b>","sample":{}}`)}); err != nil {
				return err
			}
			return w.PutHead(ctx, "o_1", catalogdomain.Head{Kind: "block", Name: "old-block", Use: 1, Created: 1})
		},
		"a choice of a version that is gone": func(w catalogdomain.Writer) error {
			return w.PutHead(ctx, "o_1", catalogdomain.Head{Kind: "block", Name: "gone-block", Use: 5, Created: 1})
		},
		"a template row that is no JSON": func(w catalogdomain.Writer) error {
			if err := w.CreateTemplate(ctx, &catalogdomain.Stored{Owner: "o_1", Name: "old-template", Version: 1, Source: "agent", CreatedAt: time.Now(), Definition: json.RawMessage(`{"name":`)}); err != nil {
				return err
			}
			return w.PutHead(ctx, "o_1", catalogdomain.Head{Kind: "template", Name: "old-template", Use: 1, Created: 1})
		},
	} {
		t.Run(name, func(t *testing.T) {
			st, err := sqlite.OpenWrapped(context.Background(), ":memory:", migrated.Driver, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { st.Close() })
			s := catalog.NewService(st.Catalog(), upper{}, kernel.NewFakeClock(time.Now()))
			if _, err := s.Make(ctx, "o_1", catalogdomain.SourceAgent, json.RawMessage(custom)); err != nil {
				t.Fatal(err)
			}
			if err := st.Catalog().Change(ctx, "o_1", bad); err != nil {
				t.Fatal(err)
			}
			list, err := s.List(ctx, "o_1")
			if err != nil || len(list.Templates) < 20 {
				t.Errorf("the agent's list: %d entries, %v", len(list.Templates), err)
			}
			all, err := s.Browse(ctx, "o_1", catalog.Query{})
			if err != nil || len(all.Items) < 38 {
				t.Errorf("the person's list: %d entries, %v", len(all.Items), err)
			}
		})
	}
}
