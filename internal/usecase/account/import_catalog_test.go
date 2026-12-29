package account_test

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

const (
	weekCard  = `{"name":"week-card","fields":[{"name":"x","type":"text"}],"html":"<p>{{x}}</p>","sample":{"x":"a"}}`
	weekCard2 = `{"name":"week-card","fields":[{"name":"x","type":"text"}],"html":"<b>{{x}}</b>","sample":{"x":"a"}}`
	goodCard  = `{"name":"good-card","fields":[],"html":"Good","sample":{}}`
	report    = `{"name":"day-report","use_for":"Reports","guide":"Name the day","slots":[{"block":"text","name":"day","required":true}],"example":{"day":"Friday"}}`
)

// exportWithCatalog exports an account with two blocks and a template;
// week-card has a second version that waits.
func exportWithCatalog(t *testing.T) []byte {
	t.Helper()
	src := testkit.New(t)
	owner, _ := src.Owner(t)
	for _, d := range []struct{ source, text string }{{"owner", weekCard}, {"agent", weekCard2}, {"owner", goodCard}, {"owner", report}} {
		_, err := src.Catalog.Make(ctx, owner, d.source, []byte(d.text))
		must(t, err)
	}
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, owner, &buf))
	return buf.Bytes()
}

func importCatalog(t *testing.T, file []byte) (*testkit.Env, kernel.OwnerID, []account.LeftOut) {
	t.Helper()
	dst := testkit.New(t)
	dest, _ := dst.Owner(t)
	out, err := dst.Accounts.Import(ctx, dest, "", bytes.NewReader(file), int64(len(file)))
	must(t, err)
	return dst, dest, out.LeftOut
}

// withDefinition changes the definition of one version in an export.
func withDefinition(t *testing.T, file []byte, table, name string, version float64, change func(map[string]any)) []byte {
	t.Helper()
	return editJSONL(t, file, table, func(r map[string]any) {
		if r["name"] != name || r["version"] != version {
			return
		}
		var d map[string]any
		must(t, json.Unmarshal([]byte(r["definition"].(string)), &d))
		change(d)
		b, err := json.Marshal(d)
		must(t, err)
		r["definition"] = string(b)
	})
}

func TestImportLeavesOutBlocksNoSaveTakes(t *testing.T) {
	file := exportWithCatalog(t)
	field := func(k string, v any) func(map[string]any) {
		return func(d map[string]any) { d["fields"].([]any)[0].(map[string]any)[k] = v }
	}
	set := func(k string, v any) func(map[string]any) { return func(d map[string]any) { d[k] = v } }
	for name, change := range map[string]func(map[string]any){
		"a style that ends early":   set("css", "a{}</STYLE><b>"),
		"a script that ends early":  set("script", "x</script><b>"),
		"no HTML":                   set("html", ""),
		"too much HTML":             set("html", strings.Repeat("a", 65<<10)),
		"a tag no block has":        set("html", "<iframe>{{x}}</iframe>"),
		"a place in a style":        set("html", `<p style="{{x}}">a</p>`),
		"a place without its field": set("html", "{{y}}"),
		"an open section":           set("html", "{{#x}}"),
		"another name":              set("name", "good-card"),
		"a field of no known type":  field("type", "code"),
		"a field name with a space": field("name", "a b"),
	} {
		t.Run(name, func(t *testing.T) {
			dst, dest, left := importCatalog(t, withDefinition(t, file, "blocks", "week-card", 1, change))
			if !slices.Equal(left, []account.LeftOut{{Kind: "block", Name: "week-card"}}) {
				t.Errorf("left out %v", left)
			}
			if _, err := dst.Catalog.Item(ctx, dest, "block", "week-card"); !kernel.Is(err, kernel.KindNotFound) {
				t.Errorf("the block is there: %v", err)
			}
			for kind, name := range map[string]string{"block": "good-card", "template": "day-report"} {
				if _, err := dst.Catalog.Item(ctx, dest, kind, name); err != nil {
					t.Errorf("%s: %v", name, err)
				}
			}
		})
	}
}

func TestImportLeavesOutOnlyAProposalItCannotUse(t *testing.T) {
	file := withDefinition(t, exportWithCatalog(t), "blocks", "week-card", 2, func(d map[string]any) { d["css"] = "</style>" })
	dst, dest, left := importCatalog(t, file)
	if !slices.Equal(left, []account.LeftOut{{Kind: "block", Name: "week-card"}}) {
		t.Errorf("left out %v", left)
	}
	h, err := dst.Store.Catalog().Head(ctx, dest, "block", "week-card")
	must(t, err)
	rows, err := dst.Store.Catalog().Versions(ctx, dest, "block", "week-card")
	must(t, err)
	if h.Use != 1 || h.Waiting != 0 || len(rows) != 1 {
		t.Errorf("head %+v, %d versions", h, len(rows))
	}
}

func TestImportLeavesOutTemplatesNobodyCouldOpen(t *testing.T) {
	file := exportWithCatalog(t)
	for name, change := range map[string]func(map[string]any){
		"no slots":           func(d map[string]any) { d["slots"] = []any{} },
		"another name":       func(d map[string]any) { d["name"] = "week-report" },
		"an example too few": func(d map[string]any) { d["example"] = map[string]any{} },
	} {
		t.Run(name, func(t *testing.T) {
			dst, dest, left := importCatalog(t, withDefinition(t, file, "templates", "day-report", 1, change))
			if !slices.Equal(left, []account.LeftOut{{Kind: "template", Name: "day-report"}}) {
				t.Errorf("left out %v", left)
			}
			if _, err := dst.Catalog.Item(ctx, dest, "template", "day-report"); !kernel.Is(err, kernel.KindNotFound) {
				t.Errorf("the template is there: %v", err)
			}
		})
	}
}

// Definitions from before a limit came are people's own: they come along.
func TestImportKeepsDefinitionsFromBeforeALimit(t *testing.T) {
	file := exportWithCatalog(t)
	for name, change := range map[string]func(map[string]any){
		"301 places":            func(d map[string]any) { d["html"] = strings.Repeat("<td>{{x}}</td>", 301) },
		"a label of 300 signs":  func(d map[string]any) { d["fields"].([]any)[0].(map[string]any)["label"] = strings.Repeat("a", 300) },
		"a title over 80 signs": func(d map[string]any) { d["title"] = strings.Repeat("a", 90) },
		"a sample of its time":  func(d map[string]any) { d["sample"] = map[string]any{"gone": "a"} },
		"151 choices": func(d map[string]any) {
			f := d["fields"].([]any)[0].(map[string]any)
			f["type"], f["choices"] = "choice", slices.Repeat([]string{"a"}, 151)
		},
	} {
		t.Run(name, func(t *testing.T) {
			dst, dest, left := importCatalog(t, withDefinition(t, file, "blocks", "week-card", 1, change))
			if len(left) != 0 {
				t.Errorf("left out %v", left)
			}
			if _, err := dst.Catalog.Item(ctx, dest, "block", "week-card"); err != nil {
				t.Error(err)
			}
		})
	}
}

// A page or template in an export can name a version of a block that only waits.
// Editing the page and filling the template use the one the owner has in use.
func TestImportedPagesUseOnlyVersionsThatWereInUse(t *testing.T) {
	const withCard = `{"name":"day-report","use_for":"Reports","guide":"Name the day","slots":[{"block":"week-card","name":"card","required":true}],"example":{"card":{"x":"a"}}}`
	src := testkit.New(t)
	owner, _ := src.Owner(t)
	add := func(source, text string) {
		_, err := src.Catalog.Make(ctx, owner, source, []byte(text))
		must(t, err)
	}
	add("owner", weekCard)
	add("owner", withCard)
	pages := map[string]string{}
	for name, data := range map[string]string{"week-card": `{"x":"a"}`, "day-report": `{"card":{"x":"a"}}`} {
		page, err := src.Library.NewPage(ctx, owner, library.UploadArtifactInput{Title: name}, name, []byte(data))
		must(t, err)
		pages[name] = page.ArtifactID
	}
	add("agent", weekCard2)
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, owner, &buf))
	named := 0
	file := editJSONL(t, buf.Bytes(), "attachments", func(r map[string]any) {
		view := r["view"].(string)
		r["view"] = strings.Replace(view, `"name":"week-card","version":1`, `"name":"week-card","version":2`, 1)
		if r["view"] != view {
			named++
		}
	})
	file = editJSONL(t, file, "templates", func(r map[string]any) { r["blocks"] = `{"week-card":2}` })
	if named != 2 {
		t.Fatalf("%d pages name the version that waits", named)
	}
	dst, dest, _ := importCatalog(t, file)
	h, err := dst.Store.Catalog().Head(ctx, dest, "block", "week-card")
	must(t, err)
	if h.Use != 1 || h.Waiting != 2 {
		t.Fatalf("head %+v", h)
	}
	version := func(view []byte) int {
		for _, f := range template.ViewFiles(view) {
			if f.Block != nil {
				return f.Block.Version
			}
		}
		return 0
	}
	for name, data := range map[string]string{"week-card": `{"x":"b"}`, "day-report": `{"card":{"x":"b"}}`} {
		_, err := dst.Library.SavePage(ctx, dest, pages[name], library.PageChange{BaseVersion: 1, Data: []byte(data)})
		must(t, err)
		post, err := dst.Store.Library().LatestPost(ctx, dest, pages[name])
		must(t, err)
		if got := version(post.Attachments[0].View); post.Seq != 2 || got != 1 {
			t.Errorf("%s: version %d of the page has block version %d", name, post.Seq, got)
		}
	}
	filled, err := dst.Catalog.Check(ctx, dest, "day-report", 0, []byte(`{"card":{"x":"c"}}`))
	must(t, err)
	if got := version(filled.View); got != 1 {
		t.Errorf("a new page has block version %d", got)
	}
}

// The words of an imported block read clean, however long they are, as those
// of a block saved here before they were checked.
func TestImportedBlockReadsClean(t *testing.T) {
	file := exportWithCatalog(t)
	long := strings.Repeat("a", 200)
	field := func(k string, v any) func(map[string]any) {
		return func(d map[string]any) { d["fields"].([]any)[0].(map[string]any)[k] = v }
	}
	set := func(k string, v any) func(map[string]any) { return func(d map[string]any) { d[k] = v } }
	for name, change := range map[string]func(map[string]any){
		"a guide with a hidden sign":      set("guide", "a\u202eb"),
		"a long guide with a hidden sign": set("guide", strings.Repeat("a", 20001)+"\u202eb"),
		"a long description on two lines": set("use_for", long+"\nb"),
		"a label on two lines":            field("label", "a\nb"),
		"a long label with a hidden sign": field("label", long+"\u202eb"),
		"a long hint on two lines":        field("hint", long+"\nb"),
	} {
		t.Run(name, func(t *testing.T) {
			dst, dest, left := importCatalog(t, withDefinition(t, file, "blocks", "week-card", 1, change))
			it, err := dst.Catalog.Item(ctx, dest, "block", "week-card")
			must(t, err)
			var d struct {
				Guide  string                         `json:"guide"`
				UseFor string                         `json:"use_for"`
				Fields []struct{ Label, Hint string } `json:"fields"`
			}
			must(t, json.Unmarshal(it.Definition, &d))
			words := []string{d.Guide, d.UseFor, d.Fields[0].Label, d.Fields[0].Hint}
			if len(left) != 0 || slices.ContainsFunc(words, func(s string) bool { return !kernel.OneCleanLine(s) }) {
				t.Errorf("left out %v, reads %q", left, words)
			}
		})
	}
}

// A choice is a value that pages hold, so it isn't changed: a block with one
// that no line may hold is left out, also past the choices a save takes.
func TestImportReadsEveryChoice(t *testing.T) {
	file := withDefinition(t, exportWithCatalog(t), "blocks", "week-card", 1, func(d map[string]any) {
		f := d["fields"].([]any)[0].(map[string]any)
		f["type"], f["choices"] = "choice", append(slices.Repeat([]string{"a"}, 100), "a\u202eb")
	})
	if _, _, left := importCatalog(t, file); !slices.Equal(left, []account.LeftOut{{Kind: "block", Name: "week-card"}}) {
		t.Errorf("left out %v", left)
	}
}

// Until v0.3.14 a template could have the name of a block, and four built-in
// templates came after people could save their own. Such a template is a
// person's own and comes along.
func TestImportKeepsTemplatesNamedBeforeTheNameWasBuiltIn(t *testing.T) {
	file := exportWithCatalog(t)
	for _, name := range []string{"table", "block", "decision"} {
		t.Run(name, func(t *testing.T) {
			renamed := withDefinition(t, file, "templates", "day-report", 1, func(d map[string]any) { d["name"] = name })
			for _, table := range []string{"templates", "catalog_heads"} {
				renamed = editJSONL(t, renamed, table, func(r map[string]any) {
					if r["name"] == "day-report" {
						r["name"] = name
					}
				})
			}
			dst, dest, left := importCatalog(t, renamed)
			rows, err := dst.Store.Catalog().Versions(ctx, dest, "template", name)
			must(t, err)
			if len(left) != 0 || len(rows) != 1 {
				t.Errorf("left out %v, %d versions", left, len(rows))
			}
		})
	}
}
