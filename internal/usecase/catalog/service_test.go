package catalog_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
)

type upper struct{}

func (upper) Render(md string) string { return "<p>" + strings.ToUpper(md) + "</p>" }

func newService(t *testing.T) *catalog.Service {
	t.Helper()
	return newServiceOver(testRepo(t))
}

func newServiceOver(repo catalogdomain.Repo) *catalog.Service {
	return catalog.NewService(repo, upper{}, kernel.NewFakeClock(time.Now()))
}

// testRepo is a store where o_1 has an account: only an open one stores anything.
func testRepo(t *testing.T) catalogdomain.Repo {
	t.Helper()
	st, err := sqlite.OpenWrapped(context.Background(), ":memory:", migrated.Driver, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Account().CreateAccount(ctx, &account.Account{ID: "o_1", Role: account.RoleOwner, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	return st.Catalog()
}

var ctx = context.Background()

const custom = `{
  "name": "db-migration",
  "use_for": "A database schema change",
  "guide": "Say what changes and how to roll back.",
  "slots": [{"name": "summary", "block": "text", "required": true}, {"name": "sql", "block": "code"}],
  "example": {"summary": "Add index", "sql": {"language": "sql", "code": "CREATE INDEX i ON t (c);"}}
}`

func TestListIncludesBuiltinsAndCustom(t *testing.T) {
	s := newService(t)
	list, err := s.List(ctx, "o_1")
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Templates) != len(template.Builtins()) || len(list.Templates) != 19 {
		t.Fatalf("want 19 built-ins, got %d", len(list.Templates))
	}
	if _, err := s.Make(ctx, "o_1", catalogdomain.SourceAgent, json.RawMessage(custom)); err != nil {
		t.Fatal(err)
	}
	list, _ = s.List(ctx, "o_1")
	last := list.Templates[len(list.Templates)-1]
	if last.Name != "db-migration" || last.Source != catalogdomain.SourceAgent || last.UseFor == "" {
		t.Fatalf("custom template missing from list: %+v", last)
	}
	other, _ := s.List(ctx, "o_2")
	if len(other.Templates) != 19 {
		t.Fatal("custom templates belong to their owner")
	}
}

func TestMakeVersionsAndReservedNames(t *testing.T) {
	s := newService(t)
	out, err := s.Make(ctx, "o_1", catalogdomain.SourceAgent, json.RawMessage(custom))
	if err != nil || out.Version != 1 || !out.Created {
		t.Fatalf("first make: %+v %v", out, err)
	}
	out, err = s.Make(ctx, "o_1", catalogdomain.SourceOwner, json.RawMessage(strings.Replace(custom, "A database schema change", "Another change", 1)))
	if err != nil || out.Version != 2 || out.Created {
		t.Fatalf("second make must add a version: %+v %v", out, err)
	}
	reserved := strings.Replace(custom, "db-migration", "ui-change", 1)
	if _, err := s.Make(ctx, "o_1", catalogdomain.SourceAgent, json.RawMessage(reserved)); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("built-in names are reserved: %v", err)
	}
	if _, err := s.Make(ctx, "o_1", catalogdomain.SourceAgent, json.RawMessage(`{"name":"x"}`)); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("invalid definition accepted: %v", err)
	}
}

func TestGetAndLookup(t *testing.T) {
	s := newService(t)
	info, err := s.Get(ctx, "o_1", "ui-change")
	if err != nil || info.Source != catalogdomain.SourceBuiltin || info.Guide == "" || len(info.Example) == 0 || info.Version != 1 {
		t.Fatalf("Get builtin: %+v %v", info, err)
	}
	if _, err := s.Get(ctx, "o_1", "nope"); !kernel.Is(err, kernel.KindNotFound) || !strings.Contains(err.Error(), "cadenza templates") {
		t.Fatalf("unknown template: %v", err)
	}
	if _, _, err := s.Lookup(ctx, "o_1", "ui-change", 2); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal("built-ins only have version 1")
	}
	if _, err := s.Make(ctx, "o_1", catalogdomain.SourceAgent, json.RawMessage(custom)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Make(ctx, "o_1", catalogdomain.SourceAgent, json.RawMessage(strings.Replace(custom, "A database schema change", "Schema change v2", 1))); err != nil {
		t.Fatal(err)
	}
	d, _, err := s.Lookup(ctx, "o_1", "db-migration", 1)
	if err != nil || d.Version != 1 || d.UseFor != "A database schema change" {
		t.Fatalf("old versions stay readable: %+v %v", d, err)
	}
	info, _ = s.Get(ctx, "o_1", "db-migration")
	if info.Version != 1 || info.Source != catalogdomain.SourceAgent {
		t.Fatalf("Get must keep the approved version: %+v", info)
	}
}

func TestCheck(t *testing.T) {
	s := newService(t)
	sha := strings.Repeat("a", 64)
	data := `{"summary":"Promo field moved","after":{"file":{"sha256":"` + sha + `","size":10,"type":"image/webp","name":"after.webp"}}}`
	c, err := s.Check(ctx, "o_1", "ui-change", 0, json.RawMessage(data))
	if err != nil {
		t.Fatal(err)
	}
	if c.Version != 1 || len(c.Files) != 1 || c.Files[0].SHA256 != sha || c.Question != nil {
		t.Fatalf("checked: %+v", c)
	}
	if !strings.Contains(string(c.View), "PROMO FIELD MOVED") {
		t.Fatalf("markdown not rendered: %s", c.View)
	}
	// Local paths are not allowed on the server.
	if _, err := s.Check(ctx, "o_1", "ui-change", 0, json.RawMessage(`{"summary":"x","after":{"file":"./a.png"}}`)); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("local path accepted on the server: %v", err)
	}
	if _, err := s.Check(ctx, "o_1", "nope", 0, json.RawMessage(`{}`)); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal("unknown template")
	}
}

func TestCheckOptionsAsksAQuestion(t *testing.T) {
	s := newService(t)
	d, _ := template.Builtin("options")
	c, err := s.Check(ctx, "o_1", "options", 0, d.Example)
	if err != nil {
		t.Fatal(err)
	}
	if c.Question == nil || len(c.Question.Choices) < 2 || c.Question.Text == "" {
		t.Fatalf("options must ask a question: %+v", c.Question)
	}
}

func TestAgentCannotSelectWaitingTemplate(t *testing.T) {
	s := newService(t)
	for _, def := range []string{custom, strings.Replace(custom, "A database schema change", "Another change", 1)} {
		if _, err := s.Make(ctx, "o_1", catalogdomain.SourceAgent, []byte(def)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Check(ctx, "o_1", "db-migration", 2, []byte(`{"summary":"Hi"}`)); err == nil {
		t.Fatal("used waiting version")
	}
}

type historyCounter struct {
	catalogdomain.Repo
	calls int
}

func (h *historyCounter) Versions(ctx context.Context, owner kernel.OwnerID, kind, name string) ([]catalogdomain.Stored, error) {
	h.calls++
	return h.Repo.Versions(ctx, owner, kind, name)
}
func TestBrowseReadsActiveOnly(t *testing.T) {
	r := &historyCounter{Repo: testRepo(t)}
	s := catalog.NewService(r, upper{}, kernel.NewFakeClock(time.Unix(100, 0)))
	for _, definition := range []string{custom, `{"name":"my-card","fields":[],"html":"Card","sample":{}}`} {
		if _, err := s.Make(ctx, "o_1", "agent", []byte(definition)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Browse(ctx, "o_1", catalog.Query{}); err != nil {
		t.Fatal(err)
	}
	if r.calls != 0 {
		t.Fatalf("browse read %d histories", r.calls)
	}
}

func TestSampleBudgetIncludesRecent(t *testing.T) {
	s := newService(t)
	for i := range 137 {
		name := fmt.Sprintf("card-%d", i)
		html := strings.Repeat("a", 8000)
		if i == 0 {
			html += strings.Repeat("b", 1000)
		}
		raw := fmt.Sprintf(`{"name":%q,"html":%q,"fields":[],"sample":{}}`, name, html)
		if _, err := s.Make(ctx, "o_1", "agent", []byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Used(ctx, "o_1", []string{"card-1", "card-2", "card-3"}); err != nil {
		t.Fatal(err)
	}
	list, err := s.Browse(ctx, "o_1", catalog.Query{})
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, group := range [][]catalog.Entry{list.Items, list.Recent} {
		for _, e := range group {
			if len(e.HTML) > 8192 {
				t.Errorf("%s: %d sample bytes", e.Name, len(e.HTML))
			}
			total += len(e.HTML)
		}
	}
	if total > 1<<20 || total == 0 {
		t.Errorf("total sample bytes: %d", total)
	}
	item, err := s.Item(ctx, "o_1", "block", "card-0")
	if err != nil || len(item.Entry.HTML) < 9000 {
		t.Fatalf("missing full sample: %v", err)
	}
}

func TestRetryWaitingDefinition(t *testing.T) {
	s := newService(t)
	for i, raw := range []string{`{"name":"small-card","html":"A","fields":[],"sample":{}}`, `{"name":"small-card","html":"B","fields":[],"sample":{}}`, `{ "html": "B", "name": "small-card", "sample":{}, "fields":[] }`} {
		out, err := s.Make(ctx, "o_1", "agent", []byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if out.Version != min(i+1, 2) || out.Waits != (i > 0) {
			t.Errorf("save %d: %+v", i, out)
		}
	}
}

func TestListsSkipInvalidTemplateText(t *testing.T) {
	repo := testRepo(t)
	svc := catalog.NewService(repo, upper{}, kernel.NewFakeClock(time.Now()))
	raw := strings.Replace(custom, "A database schema change", strings.Repeat("x", 201), 1)
	err := repo.Change(ctx, "o_1", func(w catalogdomain.Writer) error {
		if err := w.CreateTemplate(ctx, &catalogdomain.Stored{Owner: "o_1", Name: "db-migration", Version: 1, Definition: []byte(raw), Source: "agent", CreatedAt: time.Now()}); err != nil {
			return err
		}
		return w.PutHead(ctx, "o_1", catalogdomain.Head{Kind: "template", Name: "db-migration", Use: 1, Created: 1})
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := svc.List(ctx, "o_1")
	if err != nil {
		t.Fatal(err)
	}
	all, err := svc.Browse(ctx, "o_1", catalog.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Templates) != 19 || len(all.Items) != 37 {
		t.Errorf("invalid description listed: %d, %d", len(list.Templates), len(all.Items))
	}
}

func TestBrowseLeavesBlockSampleForItem(t *testing.T) {
	s := newService(t)
	raw := json.RawMessage(`{"name":"sample-card","use_for":"Cards","fields":[],"html":"<b>Sample</b>","sample":{}}`)
	if _, err := s.Make(ctx, "o_1", "pasted", raw); err != nil {
		t.Fatal(err)
	}
	list, err := s.Browse(ctx, "o_1", catalog.Query{Q: "sample-card"})
	if err != nil || len(list.Items) != 1 || list.Items[0].UseFor != "Cards" {
		t.Fatal(list, err)
	}
	if list.Items[0].HTML != "" {
		t.Error("list filled a block sample")
	}
	item, err := s.Item(ctx, "o_1", "block", "sample-card")
	if err != nil || !strings.Contains(item.Entry.HTML, "<b>Sample</b>") {
		t.Fatal(item, err)
	}
}

// Get names the version that waits, also under a name the owner deleted.
func TestGetNamesTheVersionThatWaits(t *testing.T) {
	s := newService(t)
	changed := json.RawMessage(strings.Replace(custom, "A database schema change", "Schema change v2", 1))
	for _, raw := range []json.RawMessage{json.RawMessage(custom), changed} {
		if _, err := s.Make(ctx, "o_1", catalogdomain.SourceAgent, raw); err != nil {
			t.Fatal(err)
		}
	}
	info, err := s.Get(ctx, "o_1", "db-migration")
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(info); !strings.Contains(string(raw), `"waiting":2`) {
		t.Errorf("waiting is not named: %s", raw)
	}
	if err := s.Change(ctx, "o_1", "template", "db-migration", "delete", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Make(ctx, "o_1", catalogdomain.SourceAgent, changed); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, "o_1", "db-migration"); !kernel.Is(err, kernel.KindNotFound) || !strings.Contains(err.Error(), "waits as version") {
		t.Errorf("added again after a delete: %v", err)
	}
}

func TestBlockNeedsHTML(t *testing.T) {
	_, err := newService(t).Make(ctx, "o_1", catalogdomain.SourceAgent, json.RawMessage(`{"name":"task-list","use_for":"Tasks","fields":[{"name":"task","type":"text","required":true}],"sample":{"task":"x"}}`))
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "html") {
		t.Errorf("missing html: %v", err)
	}
}
