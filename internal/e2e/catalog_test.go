package e2e

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const weeklyBlock = `{"name":"weekly-numbers","use_for":"Mondays","fields":[{"type":"text","name":"title","required":true}],"html":"<b>{{title}}</b>","sample":{"title":"First"}}`

func TestBlockPaste(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		for _, bad := range []string{"<base>", "<meta http-equiv=refresh>", "<p style='{{title}}'>", "{{other}}"} {
			var check spec.CatalogCheck
			s.api("POST", "/api/v1/catalog/check", spec.CatalogPasteInput{Text: strings.Replace(weeklyBlock, "<b>{{title}}</b>", bad, 1)}, &check)
			if len(check.Problems) == 0 {
				t.Fatalf("accepted %s", bad)
			}
		}
		var made spec.MakeTemplateOutput
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, &made)
		if made.Kind != "block" || made.Version != 1 {
			t.Fatal(made)
		}
		var preview spec.PagePreview
		s.api("POST", "/api/v1/pages/preview", spec.PagePreviewInput{Template: made.Name, Data: []byte(`{"title":"<i>"}`)}, &preview)
		if !strings.Contains(preview.HTML[firstKey(preview.HTML)], "&lt;i&gt;") {
			t.Fatal("missing escaped title", preview)
		}
	})
}

func firstKey(m map[string]string) string {
	for k := range m {
		return k
	}
	return ""
}

func TestBlockProposal(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.env["CLAUDE_CODE_SESSION_ID"] = "catalog-test"
		s.mustCadenza("login", s.url)
		s.file("weekly.json", []byte(weeklyBlock))
		s.mustCadenza("add-template", "weekly.json")
		show := s.mustCadenza("post", "--title", "Week", "--template", "weekly-numbers", "--data", `{"title":"First"}`)
		id := show["thread"].(string)
		s.file("next.json", []byte(strings.ReplaceAll(weeklyBlock, "<b>", "<strong>")))
		s.mustCadenza("add-template", "next.json")
		var item spec.CatalogItem
		path := "/api/v1/catalog/block/weekly-numbers"
		s.api("GET", path, nil, &item)
		if item.Entry.Version != 1 || item.Entry.WaitingVersion != 2 || len(item.UsedIn) != 1 {
			t.Fatalf("item: %+v", item)
		}
		s.api("POST", path+"/use", spec.CatalogUseInput{Version: 2}, nil)
		s.api("DELETE", path, nil, nil)
		var v spec.ThreadView
		s.api("GET", "/api/v1/threads/"+id, nil, &v)
		if !strings.Contains(string(v.Posts[0].Attachments[0].Data), `"version":1`) {
			t.Fatal("lost pinned version")
		}
		s.api("POST", path+"/restore", nil, nil)
	})
}

func TestOwnerTemplatePage(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
		const path = "/api/v1/artifacts/pages"
		var made spec.PublishOutput
		in := spec.PageNewInput{Title: "Report", Template: "weekly-numbers", Data: []byte(`{"title":"One"}`), RetryID: "one"}
		s.api("POST", path, in, &made)
		var replay spec.PublishOutput
		s.api("POST", path, in, &replay)
		if replay.PostID != made.PostID {
			t.Fatal("repeated page")
		}
		var thread spec.ThreadView
		s.api("GET", "/api/v1/threads/"+made.ArtifactID, nil, &thread)
		if thread.Thread.Kind != "post" {
			t.Fatal("old app", thread.Thread.Kind)
		}
		s.shows = "templates"
		if _, v := s.do(s.owner, "GET", "/api/v1/threads/"+made.ArtifactID, nil); v["thread"].(map[string]any)["kind"] != "page" {
			t.Fatal("missing page kind")
		}
		save := "/api/v1/artifacts/" + made.ArtifactID + "/page"
		edit := spec.PageSaveInput{BaseVersion: 1, Data: []byte(`{"title":"Two"}`)}
		var saved spec.NoteSaved
		s.api("POST", save, edit, &saved)
		if saved.Version != 2 {
			t.Fatal(saved)
		}
		if code, _ := s.do(s.owner, "POST", save, edit); code != 409 {
			t.Fatal("stale save", code)
		}
		var list spec.CatalogList
		s.api("GET", "/api/v1/catalog?kind=block", nil, &list)
		if len(list.Recent) != 1 || list.Recent[0].Name != in.Template {
			t.Fatal("missing recent")
		}
	})
}

func TestOwnerAddsToAgentPage(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.env["CLAUDE_CODE_SESSION_ID"] = "catalog-test"
		s.mustCadenza("login", s.url)
		show := s.mustCadenza("post", "--title", "Plan", "--data", helpExample(t, s))
		id := show["thread"].(string)
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
		var saved spec.NoteSaved
		s.api("POST", "/api/v1/artifacts/"+id+"/page", spec.PageSaveInput{BaseVersion: 1, Add: &spec.PageAdd{At: 0, Block: "weekly-numbers", Data: []byte(`{"title":"Review"}`)}}, &saved)
		if saved.Version != 2 {
			t.Fatal(saved)
		}
	})
}

func TestBlockForNote(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
		var f media.FileRef
		s.api("POST", "/api/v1/blocks/weekly-numbers/fill", spec.BlockFillInput{Data: []byte(`{"title":"One"}`)}, &f)
		if f.Block == nil || f.Block.Version != 1 || f.Type != media.TypeHTML {
			t.Fatal("not a filled block")
		}
		s.api("POST", "/api/v1/drafts", spec.DraftInput{Title: "Notes", Body: "![Numbers](" + f.Name + ")", Files: []media.FileRef{f}}, nil)
	})
}

func TestNoteChecksItsBlockAgainstTheFilledFile(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
		var f media.FileRef
		s.api("POST", "/api/v1/blocks/weekly-numbers/fill", spec.BlockFillInput{Data: []byte(`{"title":"One"}`)}, &f)
		f.Block.Data = []byte(`{"title":"Two"}`)
		if code, _ := s.do(s.owner, "POST", "/api/v1/drafts", spec.DraftInput{Title: "Notes", Body: "![Numbers](" + f.Name + ")", Files: []media.FileRef{f}}); code < 400 {
			t.Fatalf("draft accepted fields from another fill: %d", code)
		}
	})
}

func TestTemplateRights(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		owner, edit, view := w.long, w.mai, w.join("reader", "Reader")
		owner.ok("POST", "/api/v1/catalog", obj{"text": weeklyBlock})
		made := owner.ok("POST", "/api/v1/artifacts/pages", obj{"template": "weekly-numbers", "data": obj{"title": "One"}})
		id := str(made, "artifact_id")
		owner.lets(edit, id, "edit")
		owner.lets(view, id, "view")
		for _, e := range spec.Endpoints {
			if !strings.HasPrefix(e.Name, "catalog") && !strings.HasPrefix(e.Name, "page-") && e.Name != "block-fill" {
				continue
			}
			path := strings.NewReplacer("{id}", id, "{name}", "weekly-numbers", "{kind}", "block").Replace(e.Path)
			body := obj{"data": obj{"title": "Two"}, "template": "weekly-numbers"}
			switch e.Name {
			case "page-save":
				delete(body, "template")
				body["base_version"] = 1
			case "block-fill":
				delete(body, "template")
			case "catalog-use":
				body = obj{"version": 1}
			case "catalog-check", "catalog-save":
				body = obj{"text": weeklyBlock}
			}
			if code, _ := owner.do("", e.Method, path, body); code != 401 {
				t.Errorf("guest %s: %d", e.Name, code)
			}
			for _, p := range []*person{edit, view} {
				checkCatalogRole(t, p, e, path, body)
			}
		}
		owner.ok("POST", "/api/v1/artifacts/"+id+"/page", obj{"base_version": 1, "data": obj{"title": "Last"}})
	})
}

func fmtObj(v obj) string { b, _ := json.Marshal(v); return string(b) }

func TestBlockGuide(t *testing.T) {
	s := start(t)
	s.env["CLAUDE_CODE_SESSION_ID"] = "catalog-test"
	s.mustCadenza("login", s.url)
	if out, code := s.cadenza("templates", "block"); code != 0 || !strings.Contains(out, "cz-data") {
		t.Fatal("no guide for templates block")
	}
}

func TestBlockSlots(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.env["CLAUDE_CODE_SESSION_ID"] = "catalog-test"
		s.mustCadenza("login", s.url)
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
		const def = `{"name":"report-card","use_for":"Reports","guide":"Add numbers","slots":[{"block":"weekly-numbers","name":"weekly","required":true}],"example":{"weekly":{"title":"Example"}}}`
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: def}, nil)
		s.mustCadenza("post", "--title", "Report", "--template", "report-card", "--data", `{"weekly":{"title":"Numbers"}}`)
		s.mustCadenza("post", "--title", "Pages", "--data", `{"$pages":[{"id":"one","title":"Numbers","blocks":[{"block":"weekly-numbers","value":{"title":"First"}}]}]}`)
		s.api("DELETE", "/api/v1/catalog/block/weekly-numbers", nil, nil)
		var item spec.CatalogItem
		s.api("GET", "/api/v1/catalog/template/report-card", nil, &item)
		if item.Entry.Missing != "weekly-numbers" {
			t.Error("missing block not shown")
		}
		if code, _ := s.do(s.owner, "POST", "/api/v1/artifacts/pages", obj{"template": "report-card", "data": obj{"weekly": obj{"title": "New"}}}); code < 400 {
			t.Error("used deleted block")
		}
	})
}

func TestBuiltInBlockForms(t *testing.T) {
	s := start(t)
	for _, data := range []any{"hello", obj{"value": "hello"}} {
		if code, _ := s.do(s.owner, "POST", "/api/v1/pages/preview", obj{"template": "text", "data": data}); code != 200 {
			t.Errorf("text preview: %d", code)
		}
	}
}

func checkCatalogRole(t *testing.T, p *person, e spec.Endpoint, path string, body obj) {
	t.Helper()
	code, o := p.do(p.owner, e.Method, path, body)
	switch e.Name {
	case "catalog":
		if code != 200 || strings.Contains(fmtObj(o), "weekly-numbers") {
			t.Errorf("another catalog: %d", code)
		}
	case "catalog-check", "catalog-save":
		if code >= 300 {
			t.Errorf("own paste: %d", code)
		}
		if e.Name == "catalog-save" {
			p.ok("DELETE", "/api/v1/catalog/block/weekly-numbers", nil)
		}
	case "catalog-restore":
		if code < 300 {
			p.ok("DELETE", "/api/v1/catalog/block/weekly-numbers", nil)
		}
	default:
		if code < 400 {
			t.Errorf("access to owner's %s: %d", e.Name, code)
		}
	}
}

func TestCatalogSamples(t *testing.T) {
	s := start(t)
	var list spec.CatalogList
	s.api("GET", "/api/v1/catalog", nil, &list)
	if len(list.Items) != 37 {
		t.Fatalf("built-ins: %d", len(list.Items))
	}
	for _, e := range list.Items {
		if e.HTML == "" {
			t.Fatalf("missing sample for %s", e.Name)
		}
	}
}
func TestBlockPicture(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	s.file("picture.png", screenshot(t, 100, 100))
	s.file("picture.json", []byte(`{"name":"photo-card","fields":[{"name":"shot","type":"picture"}],"html":"<img data-cz-file='{{shot}}'>","sample":{}}`))
	s.mustCadenza("add-template", "picture.json")
	out := s.mustCadenza("post", "--title", "Photo", "--template", "photo-card", "--data", `{"shot":{"file":"picture.png"}}`)
	var v spec.ThreadView
	s.api("GET", "/api/v1/threads/"+str(out, "thread"), nil, &v)
	if !strings.Contains(string(v.Posts[0].Attachments[0].Data), `"pictures":[`) {
		t.Fatal("no pictures")
	}
}
func TestCatalogVersionChoice(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	for i := 1; i <= 3; i++ {
		s.file("block.json", []byte(strings.Replace(weeklyBlock, "Mondays", strings.Repeat("Monday", i), 1)))
		got := s.mustCadenza("add-template", "block.json")
		if got["waits"] != (i > 1) {
			t.Fatalf("waits %d: %v", i, got)
		}
	}
	path := "/api/v1/catalog/block/weekly-numbers"
	var before, after spec.CatalogItem
	s.api("GET", path, nil, &before)
	if before.Entry.WaitingVersion != 3 || before.Entry.Version != 1 {
		t.Fatal("waiting version not replaced")
	}
	s.api("POST", path+"/discard", nil, nil)
	s.api("GET", path, nil, &after)
	if after.Entry.WaitingVersion != 0 || after.Entry.Version != 1 {
		t.Fatal("discard changed active block")
	}
	var made spec.MakeTemplateOutput
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, &made)
	if made.Waits || made.Version != 4 {
		t.Fatal("paste did not take effect")
	}
}

func TestRefillUsesOriginalFields(t *testing.T) {
	s := start(t)
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
	var made spec.PublishOutput
	s.api("POST", "/api/v1/artifacts/pages", spec.PageNewInput{Template: "weekly-numbers", Data: []byte(`{"title":"First"}`)}, &made)
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: strings.ReplaceAll(weeklyBlock, "title", "heading")}, nil)
	s.api("POST", "/api/v1/artifacts/"+made.ArtifactID+"/page", spec.PageSaveInput{BaseVersion: 1, Data: []byte(`{"title":"Second"}`)}, nil)
}

func TestRefillKeepsAddedBlock(t *testing.T) {
	s := start(t)
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
	var made spec.PublishOutput
	s.api("POST", "/api/v1/artifacts/pages", spec.PageNewInput{Template: "bug-fix", Data: []byte(`{"symptom":"x","cause":"y"}`)}, &made)
	path := "/api/v1/artifacts/" + made.ArtifactID + "/page"
	s.api("POST", path, spec.PageSaveInput{BaseVersion: 1, Add: &spec.PageAdd{At: 1, Block: "weekly-numbers", Data: []byte(`{"title":"Added"}`)}}, nil)
	s.api("POST", path, spec.PageSaveInput{BaseVersion: 2, Data: []byte(`{"symptom":"updated","cause":"y"}`)}, nil)
	var thread spec.ThreadView
	s.api("GET", "/api/v1/threads/"+made.ArtifactID, nil, &thread)
	for _, post := range thread.Posts {
		view := string(post.Attachments[0].Data)
		if strings.Contains(view, "updated") && !strings.Contains(view, "Added") {
			t.Fatal("refill lost the added block")
		}
	}
}

func TestBlockFieldsByRole(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		owner, edit, view := w.long, w.mai, w.join("reader", "Reader")
		owner.ok("POST", "/api/v1/catalog", obj{"text": weeklyBlock})
		made := owner.ok("POST", "/api/v1/artifacts/pages", obj{"template": "weekly-numbers", "data": obj{"title": "One"}})
		id := str(made, "artifact_id")
		for role, p := range map[string]*person{"view": view, "edit": edit} {
			owner.lets(p, id, role)
			body := fmtObj(p.ok("GET", "/api/v1/threads/"+id, nil))
			if !strings.Contains(body, `"name":"weekly-numbers"`) || strings.Contains(body, `"title":"One"`) != (role == "edit") {
				t.Errorf("wrong block fields for %s: %s", role, body)
			}
		}
	})
}
func TestDraftChecksFilledBlock(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
		var f media.FileRef
		s.api("POST", "/api/v1/blocks/weekly-numbers/fill", spec.BlockFillInput{Data: []byte(`{"title":"One"}`)}, &f)
		f.Block.Data = []byte(`{"title":"Two"}`)
		if code, _ := s.do(s.owner, "POST", "/api/v1/drafts", spec.DraftInput{Title: "Notes", Body: "Notes", Files: []media.FileRef{f}}); code < 400 {
			t.Errorf("changed fields accepted: %d", code)
		}
	})
}

func TestPageAtBlockPlaceLimit(t *testing.T) {
	if raceOn {
		t.Skip("measure without race instrumentation")
	}
	s := start(t)
	key := s.session(s.pair("vm0"), "vm0-a")
	def, data := slowBlock("rows-card")
	var block obj
	if err := json.Unmarshal([]byte(def), &block); err != nil {
		t.Fatal(err)
	}
	// One section and 199 places per row, then 99 more outside it.
	block["fields"] = append(block["fields"].([]any), obj{"name": "title", "type": "text"})
	block["html"] = "{{#rows}}" + strings.Repeat("{{c0}}", 199) + "{{/rows}}" + strings.Repeat("{{title}}", 99)
	add := func() int {
		return s.call(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: mustJSON(block)}, nil)
	}
	if code := add(); code >= 300 {
		t.Fatalf("300 places: %d", code)
	}
	block["html"] = block["html"].(string) + "{{title}}"
	if code := add(); code != 400 {
		t.Errorf("301 places: %d", code)
	}
	blocks := make([]obj, 20)
	for i := range blocks {
		blocks[i] = obj{"block": "rows-card", "value": data}
	}
	layout := mustJSON(obj{"$pages": []obj{{"id": "one", "title": "One", "blocks": blocks}}})
	at := time.Now()
	s.must(key, "POST", "/api/v1/posts", spec.ShowInput{Title: "Twenty", NewThread: true, RetryID: "twenty", Attachments: []spec.Attachment{{Template: "@pages", Data: layout}}})
	t.Logf("20 blocks at the limit: %v", time.Since(at))
}

func TestDraftAddsEarlierFill(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
		var f media.FileRef
		s.api("POST", "/api/v1/blocks/weekly-numbers/fill", spec.BlockFillInput{Data: []byte(`{"title":"One"}`)}, &f)
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: strings.Replace(weeklyBlock, "<b>", "<strong>", 1)}, nil)
		in := spec.DraftInput{Title: "Notes", Body: "Notes", Files: []media.FileRef{f}}
		var draft spec.DraftOutput
		s.api("POST", "/api/v1/drafts", in, &draft)
		in.ID, in.Revision = draft.ID, &draft.Revision
		f.Block.Data = []byte(`{"title":"Two"}`)
		if code, _ := s.do(s.owner, "POST", "/api/v1/drafts", in); code < 400 {
			t.Error("accepted changed fields for an existing file")
		}
	})
}
