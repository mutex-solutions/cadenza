package e2e

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

const (
	dayCard   = `{"name":"day-card","fields":[{"type":"text","name":"day","required":true}],"html":"<b>{{day}}</b>","sample":{"day":"Monday"}}`
	whoCard   = `{"name":"day-card","fields":[{"type":"text","name":"day","required":true},{"type":"text","name":"who","required":true}],"html":"<b>{{day}} {{who}}</b>","sample":{"day":"Monday","who":"An"}}`
	dateCard  = `{"name":"day-card","fields":[{"type":"text","name":"date","required":true}],"html":"<b>{{date}}</b>","sample":{"date":"Monday"}}`
	dayReport = `{"name":"day-report","use_for":"Reports","guide":"Name the day","slots":[{"block":"day-card","name":"card","required":true}],"example":{"card":{"day":"Friday"}}}`
	cardPath  = "/api/v1/catalog/block/day-card"
)

func (s *system) addDefinition(text string) map[string]any {
	s.t.Helper()
	s.file("definition.json", []byte(text))
	return s.mustCadenza("add-template", "definition.json")
}

// cardVersion makes a page from day-report and says which version filled it.
func (s *system) cardVersion(card obj) (int, obj) {
	s.t.Helper()
	code, o := s.do(s.owner, "POST", "/api/v1/artifacts/pages", obj{"template": "day-report", "title": "Report", "data": obj{"card": card}})
	if code >= 300 {
		return 0, o
	}
	var v spec.ThreadView
	s.api("GET", "/api/v1/threads/"+str(o, "artifact_id"), nil, &v)
	var view struct {
		Slots []struct {
			Value struct {
				File struct {
					Block struct{ Version int }
				}
			}
		}
	}
	if err := json.Unmarshal(v.Posts[0].Attachments[0].Data, &view); err != nil || len(view.Slots) != 1 {
		s.t.Fatalf("view: %v %s", err, v.Posts[0].Attachments[0].Data)
	}
	return view.Slots[0].Value.File.Block.Version, o
}

// nextMilli returns in the next millisecond, the unit stored times have.
func nextMilli() {
	for at := time.Now().UnixMilli(); time.Now().UnixMilli() <= at; {
		runtime.Gosched()
	}
}

func TestTemplateKeepsTheBlockVersionItWasMadeWith(t *testing.T) {
	for what, next := range map[string]string{"a new needed field": whoCard, "a renamed field": dateCard} {
		t.Run(what, func(t *testing.T) {
			onEachDB(t, nil, func(t *testing.T, s *system) {
				s.env["CLAUDE_CODE_SESSION_ID"] = "versions-test"
				s.mustCadenza("login", s.url)
				s.addDefinition(dayCard)
				s.addDefinition(dayReport)
				s.addDefinition(next)
				s.api("POST", cardPath+"/use", spec.CatalogUseInput{Version: 2}, nil)
				if v, o := s.cardVersion(obj{"day": "Tuesday"}); v != 1 {
					t.Errorf("the person's page after version 2 of its block: version %d %v", v, o)
				}
				if out, code := s.cadenza("post", "--title", "Report", "--template", "day-report", "--data", `{"card":{"day":"Tuesday"}}`); code != 0 {
					t.Errorf("the agent's post: %s", out)
				}
				if out, code := s.cadenza("templates", "day-report"); code != 0 || !strings.Contains(out, `"blocks"`) {
					t.Errorf("the agent isn't told the fields of version 1: %s", out)
				}
				// An older app shows the fields of the version in use.
				newer := obj{"day": "Tuesday", "who": "An"}
				if next == dateCard {
					newer = obj{"date": "Tuesday"}
				}
				if v, o := s.cardVersion(newer); v != 2 {
					t.Errorf("fields of the version in use: version %d %v", v, o)
				}
				if out, code := s.cadenza("post", "--title", "Report", "--template", "day-report", "--data", fmtObj(obj{"card": newer})); code != 0 {
					t.Errorf("the agent's post with them: %s", out)
				}
				s.api("POST", cardPath+"/use", spec.CatalogUseInput{Version: 1}, nil)
				if v, o := s.cardVersion(obj{"day": "Tuesday"}); v != 1 {
					t.Errorf("after going back: version %d %v", v, o)
				}
			})
		})
	}
}

func TestTemplateMadeWhileABlockWaitedKeepsTheOneInUse(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.env["CLAUDE_CODE_SESSION_ID"] = "waiting-test"
		s.mustCadenza("login", s.url)
		s.addDefinition(dayCard)
		s.addDefinition(strings.ReplaceAll(dayCard, "b>", "s>"))
		s.addDefinition(dayReport)
		s.api("POST", cardPath+"/use", spec.CatalogUseInput{Version: 2}, nil)
		if v, o := s.cardVersion(obj{"day": "Tuesday"}); v != 1 {
			t.Errorf("a page after choosing the version that waited: version %d %v", v, o)
		}
		var item spec.CatalogItem
		s.api("GET", "/api/v1/catalog/template/day-report", nil, &item)
		if len(item.Blocks) != 1 || item.Blocks[0].Version != 1 || item.Blocks[0].InUse != 2 || item.Entry.Source != "agent" {
			t.Errorf("the template's page doesn't say so: %+v from %q", item.Blocks, item.Entry.Source)
		}
	})
}

func TestPageWithTheNewerBlockStaysEditable(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: dayCard}, nil)
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: dayReport}, nil)
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: whoCard}, nil)
		_, made := s.cardVersion(obj{"day": "Tuesday", "who": "An"})
		path := "/api/v1/artifacts/" + str(made, "artifact_id") + "/page"
		if code, o := s.do(s.owner, "POST", path, obj{"base_version": 1, "data": obj{"card": obj{"day": "Friday", "who": "Long"}}}); code != 200 {
			t.Fatalf("edit: %d %v", code, o)
		}
	})
}

func TestTemplateAddedAgainTakesTheBlockInUse(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		save := func(text string) (out spec.MakeTemplateOutput) {
			s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: text}, &out)
			return out
		}
		save(dayCard)
		save(dayReport)
		nextMilli()
		save(strings.Replace(strings.Replace(dayCard, "<b>", "<i>", 1), "</b>", "</i>", 1))
		if v, o := s.cardVersion(obj{"day": "Tuesday"}); v != 1 {
			t.Errorf("before: version %d %v", v, o)
		}
		var item spec.CatalogItem
		s.api("GET", "/api/v1/catalog/template/day-report", nil, &item)
		if len(item.Blocks) != 1 || item.Blocks[0].Version != 1 || item.Blocks[0].InUse != 2 {
			t.Errorf("the template's page says %+v", item.Blocks)
		}
		if out := save(dayReport); out.Version != 2 {
			t.Errorf("saved as %+v", out)
		}
		if out := save(dayReport); out.Version != 2 {
			t.Errorf("a repeat made %+v", out)
		}
		if v, o := s.cardVersion(obj{"day": "Tuesday"}); v != 2 {
			t.Errorf("after: version %d %v", v, o)
		}
	})
}

func TestChoosingAnEarlierVersionKeepsTheProposal(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.env["CLAUDE_CODE_SESSION_ID"] = "versions-test"
		s.mustCadenza("login", s.url)
		s.addDefinition(dayCard)
		s.addDefinition(whoCard)
		s.api("POST", cardPath+"/use", spec.CatalogUseInput{Version: 2}, nil)
		s.addDefinition(dateCard)
		s.api("POST", cardPath+"/use", spec.CatalogUseInput{Version: 1}, nil)
		var item spec.CatalogItem
		s.api("GET", cardPath, nil, &item)
		if item.Entry.Version != 1 || item.Entry.WaitingVersion != 3 {
			t.Fatalf("entry: %+v", item.Entry)
		}
	})
}

// addAgain adds the deleted day-card as an agent or as the person.
func addAgain(t *testing.T, s *system, by string) {
	t.Helper()
	if by == "agent" {
		if out := s.addDefinition(dayCard); out["waits"] != true {
			t.Errorf("added again: %v", out)
		}
		return
	}
	var check spec.CatalogCheck
	s.api("POST", "/api/v1/catalog/check", spec.CatalogPasteInput{Text: dayCard}, &check)
	if len(check.Problems) != 0 || len(check.Warnings) != 1 || !strings.Contains(check.Warnings[0], "deleted") {
		t.Errorf("check: %+v", check)
	}
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: dayCard}, nil)
}

func TestDeletedBlockComesBackAsAWaitingVersion(t *testing.T) {
	for _, by := range []string{"agent", "person"} {
		t.Run(by, func(t *testing.T) {
			onEachDB(t, nil, func(t *testing.T, s *system) {
				s.env["CLAUDE_CODE_SESSION_ID"] = "versions-test"
				s.mustCadenza("login", s.url)
				s.addDefinition(dayCard)
				s.addDefinition(dayReport)
				s.addDefinition(dateCard) // waits when the block is deleted
				s.api("DELETE", cardPath, nil, nil)
				if code, _ := s.do(s.owner, "GET", cardPath, nil); code != 404 {
					t.Errorf("a proposal from before keeps the deleted block open: %d", code)
				}
				addAgain(t, s, by)
				// Nothing is back until the person chooses.
				if v, _ := s.cardVersion(obj{"day": "Tuesday"}); v != 0 {
					t.Errorf("the template works before the choice: version %d", v)
				}
				if out, code := s.cadenza("templates", "day-card"); code == 0 {
					t.Errorf("an agent can use it before the choice: %s", out)
				}
				if code, _ := s.do(s.owner, "POST", "/api/v1/blocks/day-card/fill", obj{"data": obj{"day": "Tuesday"}}); code < 400 {
					t.Errorf("filled before the choice: %d", code)
				}
				var list spec.CatalogList
				s.api("GET", "/api/v1/catalog?q=day-card", nil, &list)
				if len(list.Items) != 1 || list.Items[0].Missing != "day-card" || list.Items[0].WaitingVersion != 3 {
					t.Errorf("not offered: %+v", list.Items)
				}
				s.api("POST", cardPath+"/discard", nil, nil)
				if code, _ := s.do(s.owner, "GET", cardPath, nil); code != 404 {
					t.Errorf("discarded, still there: %d", code)
				}
				s.addDefinition(dayCard)
				s.api("POST", cardPath+"/use", spec.CatalogUseInput{Version: 4}, nil)
				if v, o := s.cardVersion(obj{"day": "Tuesday"}); v == 0 {
					t.Errorf("the template after the block is back: %v", o)
				}
			})
		})
	}
}

func TestNameOfTheOtherKindSaysWhy(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: dayCard}, nil)
		s.api("DELETE", cardPath, nil, nil)
		code, o := s.do(s.owner, "POST", "/api/v1/catalog", obj{"text": strings.ReplaceAll(strings.ReplaceAll(dayReport, "day-card", "text"), "day-report", "day-card")})
		if code != 409 && code != 400 {
			t.Fatalf("a template took the name of a deleted block: %d %v", code, o)
		}
		code, o = s.do(s.owner, "POST", "/api/v1/catalog", obj{"text": `{"name":"day-card","use_for":"x","guide":"x","slots":[{"name":"card","block":"text","required":true}],"example":{"card":"x"}}`})
		if code != 409 || !strings.Contains(fmtObj(o), "you deleted") {
			t.Fatalf("no reason: %d %v", code, o)
		}
	})
}
