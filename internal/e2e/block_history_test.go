package e2e

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestBlockHistoryOnDemand(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		key := s.session(s.pair("vm0"), "vm0-a")
		for _, label := range []string{"One", "Two", "Three", "Four"} {
			if code := s.call(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: json.RawMessage(strings.Replace(weeklyBlock, "Mondays", label, 1))}, nil); code >= 300 {
				t.Fatal(code)
			}
		}
		path := "/api/v1/catalog/block/weekly-numbers"
		for q, want := range map[string]int{"?version=19": 404, "?version=two": 400} {
			if code, _ := s.do(s.owner, "GET", path+q, nil); code != want {
				t.Errorf("%s: got %d want %d", q, code, want)
			}
		}
		for _, q := range []string{"", "?version=2"} {
			var item spec.CatalogItem
			s.api("GET", path+q, nil, &item)
			if len(item.Versions) != 4 || !strings.Contains(string(item.Definition), "One") {
				t.Fatal("lost active definition or version numbers")
			}
			for _, v := range item.Versions {
				want := v.Version == 1 || v.Version == 4 || q != "" && v.Version == 2
				if (len(v.Definition) > 0 && string(v.Definition) != "null") != want {
					t.Errorf("%s version %d: want definition %v", q, v.Version, want)
				}
			}
		}
	})
}

func TestEditWithEarlierBlock(t *testing.T) {
	for _, step := range []string{"changed", "removed"} {
		t.Run(step, func(t *testing.T) {
			onEachTown(t, func(t *testing.T, w *town) {
				owner, editor := w.long, w.mai
				owner.newNotesFollowLevel()
				owner.ok("POST", "/api/v1/catalog", obj{"text": weeklyBlock})
				f := owner.ok("POST", "/api/v1/blocks/weekly-numbers/fill", obj{"data": obj{"title": "One"}})
				files := []obj{f}
				d := owner.ok("POST", "/api/v1/drafts", obj{"title": "Week", "body": "One", "files": files})
				id := str(owner.ok("POST", "/api/v1/drafts/"+str(d, "id")+"/publish", nil), "artifact_id")
				owner.lets(editor, id, "edit")
				path := "/api/v1/artifacts/" + id
				page := owner.ok("POST", "/api/v1/artifacts/pages", obj{"template": "weekly-numbers", "data": obj{"title": "One"}})
				owner.lets(editor, str(page, "artifact_id"), "edit")
				pagePath := "/api/v1/artifacts/" + str(page, "artifact_id")
				if step == "removed" {
					owner.ok("DELETE", "/api/v1/catalog/block/weekly-numbers", nil)
				} else {
					owner.ok("POST", "/api/v1/catalog", obj{"text": strings.ReplaceAll(weeklyBlock, "title", "heading")})
				}
				editor.ok("POST", path+"/note", obj{"base_version": 1, "body": "Two", "files": files})
				editor.ok("POST", path+"/put-back", obj{"version": 1, "base_version": 2})
				owner.ok("POST", path+"/note", obj{"base_version": 3, "body": "Four", "files": files})
				editor.gets("only the owner fills the page", 404, "", "POST", pagePath+"/page", obj{"base_version": 1, "data": obj{"title": "Two"}})
				owner.ok("POST", pagePath+"/page", obj{"base_version": 1, "data": obj{"title": "Two"}})
				editor.ok("POST", pagePath+"/put-back", obj{"base_version": 2, "version": 1})
				owner.ok("POST", pagePath+"/page", obj{"base_version": 3, "data": obj{"title": "Four"}})
				checkFrozenCopy(t, w, path)
				key := editor.session(editor.pair("desk"), "desk-a")
				for _, person := range []*person{owner, editor} {
					person.ok("POST", "/api/v1/access/level", obj{"level": 4})
				}
				for range 2 {
					if code, resp := editor.do(key, "POST", "/api/v1/shared-artifacts/"+id+"/note", obj{"base_version": 4, "body": "Agent edit"}); code >= 300 {
						t.Errorf("agent save: %d %v", code, resp)
						return
					}
				}
				// The phone starts a live draft from a saved version, then saves by revision.
				draft := owner.ok("POST", "/api/v1/drafts", obj{"new_id": "d_abcdefghijklmnopqrstuvwxyz", "artifact_id": id, "base_title": "Week", "revision": 0, "title": "Week", "body": "Five", "live": true, "base_version": 5, "files": files})
				saved := owner.ok("POST", "/api/v1/drafts", obj{"id": draft["id"], "revision": draft["revision"], "title": "Week", "body": "Six", "live": true, "base_version": 5, "files": files})
				owner.ok("POST", fmt.Sprintf("/api/v1/drafts/%s/publish?revision=%.0f&keep=true", saved["id"], saved["revision"]), nil)
				note := owner.ok("GET", path+"/note", nil)
				if str(note, "body") != "Six" || !strings.Contains(fmtObj(note), "weekly-numbers") {
					t.Error("live save lost text or block")
				}
			})
		})
	}
}

func checkFrozenCopy(t *testing.T, w *town, path string) {
	reader := w.join("reader", "Reader")
	w.long.ok("POST", path+"/send", obj{"to": "@reader"})
	items := list(reader.ok("GET", "/api/v1/shared?what=copy", nil), "items")
	if len(items) != 1 {
		t.Fatalf("copies: %v", items)
	}
	id := str(items[0], "id")
	reader.ok("POST", "/api/v1/shared/"+id+"/decide", obj{"decision": "once"})
	frozen := reader.ok("GET", "/api/v1/shared/"+id, nil)
	if !strings.Contains(fmtObj(frozen), "weekly-numbers") {
		t.Error("copy lost block")
	}
	reader.gets("a copy is not an editable note", 404, "", "POST", "/api/v1/artifacts/"+id+"/note", obj{"base_version": 4, "body": "New"})
}
