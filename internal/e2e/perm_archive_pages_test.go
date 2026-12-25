package e2e

// Archiving by agents, and pages: an agent archives its own work and others'
// only with your setting; links in pages stay inside the post; the limits hold.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// archive is agent a archiving an artifact.
func (s *system) archive(a agent, thread string) (int, obj) {
	s.t.Helper()
	return s.do(a.key, "POST", "/api/v1/threads/"+thread+"/archive", nil)
}

func (s *system) status(thread string) string {
	s.t.Helper()
	sum, _ := s.thread(thread)["thread"].(obj)
	return str(sum, "status")
}

// keeps checks that a's archiving of thread is refused and it stays as it was.
func (s *system) keeps(why string, a agent, thread string, want ...int) {
	s.t.Helper()
	code, out := s.archive(a, thread)
	s.refused(why, code, out, want...)
	if s.status(thread) == "archived" {
		s.t.Fatalf("%s: it was archived", why)
	}
}

// An agent archives what it made. Other agents' work stays unless you turned
// the setting on, and only you change that setting.
func TestAnAgentArchivesOnlyItsOwnWork(t *testing.T) {
	onEachDB(t, []string{fArchive}, func(t *testing.T, s *system) {
		tm := s.team()
		w, mine := s.make(tm.maker, "Plan"), s.make(tm.sibling, "Mine")
		s.keeps("a sibling that reads it", tm.sibling, w.thread, http.StatusForbidden)
		s.keeps("an outsider", tm.outsider, w.thread, http.StatusForbidden, http.StatusNotFound)
		for _, a := range []agent{tm.sibling, tm.outsider} {
			code, out := s.do(a.key, "POST", "/api/v1/retention", obj{"agents_archive_others": true})
			s.refused("an agent turning the setting on", code, out, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound)
		}
		if s.must(s.owner, "GET", "/api/v1/retention", nil)["agents_archive_others"] != false {
			t.Fatal("the setting must be off until you turn it on")
		}
		s.keeps("after the refused setting", tm.sibling, w.thread, http.StatusForbidden)
		if code, out := s.archive(tm.sibling, mine.thread); code >= 300 || s.status(mine.thread) != "archived" {
			t.Fatalf("its own work: %d %v", code, out)
		}
		if by, _ := s.thread(mine.thread)["archived_by"].(obj); str(by, "agent") == "" {
			t.Fatal("Archived doesn't say which agent did it")
		}
	})
}

// With the setting on, an agent archives other agents' work it can read:
// never yours, never what it can't read, never what is hidden from it.
func TestTheArchiveSettingCoversOnlyReadableAgentWork(t *testing.T) {
	onEachDB(t, []string{fArchive}, func(t *testing.T, s *system) {
		tm := s.team()
		s.must(s.owner, "POST", "/api/v1/retention", obj{"agents_archive_others": true})
		unread, hidden, asking := s.make(tm.maker, "Unread"), s.make(tm.maker, "Hidden"), s.make(tm.maker, "Asking")
		s.must(s.owner, "POST", "/api/v1/artifacts/"+hidden.thread+"/access", obj{"rule": spec.RuleFollow, "hidden": true})
		s.keeps("what it can't read", tm.outsider, unread.thread, http.StatusForbidden, http.StatusNotFound)
		s.keeps("what is hidden from it", tm.sibling, hidden.thread, http.StatusNotFound)

		s.setLevel(spec.LevelEverything)
		canvas := s.ownerCanvas()
		upload, _ := s.ownerUpload("Brief", "brief.html", []byte("<p>brief"))
		s.keeps("your canvas", tm.sibling, canvas, http.StatusForbidden)
		s.keeps("your upload", tm.sibling, upload, http.StatusForbidden)

		s.mustAsk(tm.maker, asking, "Ship on Friday?")
		s.keeps("another agent's open question", tm.sibling, asking.thread, http.StatusConflict)
		if code, out := s.archive(tm.sibling, unread.thread); code >= 300 || s.status(unread.thread) != "archived" {
			t.Fatalf("another agent's readable work, with the setting on: %d %v", code, out)
		}
	})
}

// Being allowed to edit an artifact doesn't allow archiving it.
func TestEditingDoesNotGiveArchiving(t *testing.T) {
	onEachDB(t, []string{fArchive, fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		w, _, _ := s.shared(tm, "Plan")
		s.keeps("an editor", tm.outsider, w.thread, http.StatusForbidden)
		canvas := s.ownerCanvas()
		s.allowEdit(tm.outsider, canvas)
		s.keeps("an editor of your canvas", tm.outsider, canvas, http.StatusForbidden)
	})
}

// pages posts a paged artifact as a.
func (s *system) pages(a agent, pages []obj) (int, obj) {
	s.t.Helper()
	postN++
	return s.do(a.key, "POST", "/api/v1/posts", obj{"title": "Pages", "new_thread": true, "retry_id": fmt.Sprintf("pg%d", postN),
		"attachments": []obj{{"template": "@pages", "version": 1, "data": obj{"$pages": pages}}}})
}

func page(id, text string) obj {
	return obj{"id": id, "title": "Page " + id, "blocks": []obj{{"name": id + "_text", "block": "text", "value": text}}}
}

// Links in pages stay inside the post: a link to a page that isn't there is
// refused, and a link to another place in the app is never drawn as a link.
func TestPageLinksStayInsideThePost(t *testing.T) {
	onEachDB(t, []string{fPages}, func(t *testing.T, s *system) {
		a := s.agentOn(s.pair("vm0"), "maker")
		code, out := s.pages(a, []obj{page("start", "See the [plan](#plan)."), page("plan", "Back to [start](#start/start_text).")})
		if code != http.StatusCreated {
			t.Fatalf("links between pages: %d %v", code, out)
		}
		for _, link := range []string{"#nowhere", "#plan/missing", "#Start"} {
			code, out = s.pages(a, []obj{page("start", "See [this]("+link+")."), page("plan", "Plan.")})
			s.refused("a link to "+link, code, out, http.StatusBadRequest)
		}
		for _, link := range []string{"/a/t_other", "/settings/sharing", "../library", "?page=plan", "javascript:alert(1)", "data:text/html,x", "cadenza://open"} {
			code, out = s.pages(a, []obj{page("start", "Tap [Approve]("+link+") to go on.")})
			if code == http.StatusBadRequest {
				continue
			}
			raw, _ := json.Marshal(s.thread(str(out, "thread")))
			if strings.Contains(string(raw), `href=\"`+link) {
				t.Fatalf("a link to %s is drawn inside the app: %s", link, raw)
			}
		}
		code, out = s.pages(a, []obj{page("start", "Read [the docs](https://example.com/docs).")})
		raw, _ := json.Marshal(s.thread(str(out, "thread")))
		if code != http.StatusCreated || !strings.Contains(string(raw), "noopener") || !strings.Contains(string(raw), "_blank") {
			t.Fatalf("a link to another site must open outside the app: %d %s", code, raw)
		}
	})
}

// The limits of a paged post, and the names in it: one over is refused, a
// title is one clean line, and no key beside the pages is taken.
func TestPageLimitsAndNames(t *testing.T) {
	onEachDB(t, []string{fPages}, func(t *testing.T, s *system) {
		a := s.agentOn(s.pair("vm0"), "maker")
		many := func(n int) []obj {
			out := make([]obj, n)
			for i := range out {
				out[i] = page(fmt.Sprintf("p%d", i), "Text.")
			}
			return out
		}
		blocks := func(n int, text string) obj {
			p := obj{"id": "big", "title": "Big"}
			list := make([]obj, n)
			for i := range list {
				list[i] = obj{"block": "text", "value": text}
			}
			p["blocks"] = list
			return p
		}
		named := func(title string) []obj { p := page("start", "Text."); p["title"] = title; return []obj{p} }
		for what, pages := range map[string][]obj{
			"65 pages":                 many(65),
			"31 blocks on a page":      {blocks(31, "Text.")},
			"a part of 20,001 letters": {page("start", strings.Repeat("a", 20001))},
			"data over 256 KB":         {blocks(14, strings.Repeat("a", 19000))},
			"a title that turns":       named("Plan \u202Enalp"),
			"a title of two lines":     named("Plan\nApproved by Cadenza"),
			"an empty title":           named(" "),
			"a page id with a slash":   {page("a/b", "Text.")},
			"the same page id twice":   {page("start", "One."), page("start", "Two.")},
			"no blocks":                {{"id": "start", "title": "Start", "blocks": []obj{}}},
			"an unknown block":         {{"id": "start", "title": "Start", "blocks": []obj{{"block": "html", "value": "<b>x</b>"}}}},
			"an unknown key on a page": {{"id": "start", "title": "Start", "html": "<b>x</b>", "blocks": []obj{{"block": "text", "value": "x"}}}},
		} {
			code, out := s.pages(a, pages)
			s.refused(what, code, out, http.StatusBadRequest)
		}
		if code, out := s.pages(a, many(64)); code != http.StatusCreated {
			t.Fatalf("64 pages fit: %d %v", code, out)
		}
		if n := len(list(s.must(s.owner, "GET", "/api/v1/library", nil), "items")); n != 1 {
			t.Fatalf("refused posts left artifacts: %d in the library, want 1", n)
		}
	})
}
