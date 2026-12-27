package e2e

// What an agent can still tell of a private note: from a number, from a call
// it made while it was allowed, and from an app that names no audience.

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The totals of `cadenza status` don't move when you write a note for yourself.
func TestNoNumberTellsAnAgentOfAPrivateNote(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		a := s.agentOn(s.pair("vm0"), "reader")
		s.make(a, "Its own work")
		usage := func() string { return jsonText(s.must(a.key, "GET", "/api/v1/session/usage", nil)) }
		before := usage()
		s.newNote(secretWord, obj{"files": []any{s.uploadAs(s.owner, "shot.png", []byte("a picture"))}})
		if after := usage(); after != before {
			t.Fatalf("an agent's totals before a private note: %s, after it: %s", before, after)
		}
	})
}

// A session that was let edit a note and is no longer hears of its reply's
// files what it hears of a reply nobody sent, once the note is private.
func TestAnEarlierEditorIsNotToldThatAPrivateNoteIsThere(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		a := s.agentOn(s.pair("vm0"), "editor")
		note, _, _ := s.newNote(secretWord, obj{"only_you": false})
		grant := s.allowEdit(a, note)
		code, out := s.do(a.key, "POST", "/api/v1/posts", obj{"thread_id": note, "title": secretWord, "retry_id": "edit-0001", "base_version": 1,
			"attachments": []obj{{"template": "note", "data": obj{"body": "in summer"}}}})
		if code != http.StatusCreated {
			t.Fatalf("the editor's version: %d %v", code, out)
		}
		reply := str(s.must(s.owner, "POST", "/api/v1/replies", obj{"thread_id": note, "post_id": out["post"], "kind": "note", "text": "Shorter", "send_id": "send-0001"}), "reply")
		s.must(s.owner, "DELETE", "/api/v1/grants/"+grant, nil)
		s.must(s.owner, "POST", "/api/v1/artifacts/"+note+"/access", obj{"rule": spec.RuleOwnerOnly, "hidden": true})
		if s.canRead(a.key, note) || s.listed(a.key, note) {
			t.Fatal("the note is private")
		}
		if code, out := s.do(a.key, "GET", "/api/v1/replies/"+reply+"/files", nil); code != http.StatusNotFound || strings.Contains(jsonText(out), note) {
			t.Fatalf("the files of its reply: %d %v, want not found as for any other id", code, out)
		}
	})
}

// The same for the questions it asked in another agent's work: waiting for the
// answers says what it says of ids nobody has, also once the work is deleted.
func TestAnEarlierEditorHearsNothingOfItsQuestionsInAPrivateArtifact(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		maker, a := s.agentOn(s.pair("vm0"), "maker"), s.agentOn(s.pair("vm1"), "editor")
		w := s.make(maker, secretWord)
		grant := s.allowEdit(a, w.thread)
		code, out := s.version(a, w.thread, secretWord, 1)
		if code != http.StatusCreated {
			t.Fatalf("the editor's version: %d %v", code, out)
		}
		w.post = str(out, "post")
		answered, open := s.mustAsk(a, w, "Blue?"), s.mustAsk(a, w, "Round?")
		s.must(s.owner, "POST", "/api/v1/questions/"+answered+"/answer", obj{"text": "blue"})
		same := func(when string) {
			t.Helper()
			for path, id := range map[string]string{"/api/v1/questions/%s/wait?timeout=1": answered, "/api/v1/questions/%s/wait?timeout=1&open": open, "/api/v1/posts/%s/answers?timeout=1": w.post} {
				hears := func(id string) string {
					code, out := s.do(a.key, "GET", strings.Replace(path, "%s", id, 1), nil)
					return said(jsonText(code)+" "+jsonText(out), id)
				}
				if got, want := hears(id), hears(madeUp(id)); got != want {
					t.Errorf("%s, %s:\n%s\nof an id nobody has:\n%s", when, path, got, want)
				}
			}
		}
		s.must(s.owner, "DELETE", "/api/v1/grants/"+grant, nil)
		if code, _ := s.do(a.key, "GET", "/api/v1/questions/"+answered+"/wait?timeout=1", nil); code != http.StatusForbidden {
			t.Errorf("while it sees the title: %d, want to hear that its permission ended", code)
		}
		s.must(s.owner, "POST", "/api/v1/artifacts/"+w.thread+"/access", obj{"rule": spec.RuleOwnerOnly, "hidden": true})
		same("private")
		s.must(s.owner, "DELETE", "/api/v1/artifacts/"+w.thread, nil)
		same("private, then deleted")
	})
}

// startsPrivate fails unless artifact id is in no list of a's and can't be opened.
func (s *system) startsPrivate(what string, a agent, id string) {
	s.t.Helper()
	if reads, lists := s.canRead(a.key, id), s.listed(a.key, id); reads || lists {
		s.t.Errorf("%s: an agent reads it: %v, lists it: %v", what, reads, lists)
	}
}

// Apps from before live drafts save a draft and publish it, and say nothing of
// who can read the note.
func TestANotePublishedByAnAppWithoutLiveDraftsStartsPrivate(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.setLevel(spec.LevelEverything)
		a := s.agentOn(s.pair("vm0"), "reader")
		d := s.must(s.owner, "POST", "/api/v1/drafts", obj{"title": secretWord, "body": "in spring"})
		s.startsPrivate("draft and Publish", a, str(s.must(s.owner, "POST", "/api/v1/drafts/"+str(d, "id")+"/publish", nil), "artifact_id"))
		// A save that keeps itself, into a note deleted meanwhile, starts a new one.
		gone, _, _ := s.newNote("Gone", nil)
		s.must(s.owner, "DELETE", "/api/v1/artifacts/"+gone, nil)
		d = s.must(s.owner, "POST", "/api/v1/drafts", obj{"artifact_id": gone, "base_version": 1, "title": secretWord, "body": "in autumn", "live": true})
		s.startsPrivate("a save into a deleted note", a, str(s.must(s.owner, "POST", "/api/v1/drafts/"+str(d, "id")+"/publish?keep=true&revision="+jsonText(d["revision"]), nil), "artifact_id"))
		// Who chose that agents see new notes gets that from these apps too.
		s.newNotesFollowLevel()
		d = s.must(s.owner, "POST", "/api/v1/drafts", obj{"title": "Open", "body": "in winter"})
		if open := str(s.must(s.owner, "POST", "/api/v1/drafts/"+str(d, "id")+"/publish", nil), "artifact_id"); !s.canRead(a.key, open) {
			t.Error("a note that follows the level by the setting: an agent can't read it")
		}
	})
}

// The phone app of v0.3.15 sends a filled template with the rule alone.
func TestAPageFromTheLastPhoneAppStartsPrivate(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		a := s.agentOn(s.pair("vm0"), "reader")
		page := s.must(s.owner, "POST", "/api/v1/artifacts/pages", obj{"template": "note", "data": obj{"body": "in spring"}, "title": secretWord,
			"retry_id": "page-0001", "rule": spec.RuleOwnerOnly})
		s.startsPrivate("a page of the phone app", a, str(page, "artifact_id"))
		// An app that says agents may see the title is taken at its word.
		in := obj{"template": "note", "data": obj{"body": "in spring"}, "title": secretWord, "retry_id": "page-0002", "rule": spec.RuleOwnerOnly, "hidden": false}
		listed := str(s.must(s.owner, "POST", "/api/v1/artifacts/pages", in), "artifact_id")
		if !s.listed(a.key, listed) || s.canRead(a.key, listed) {
			t.Error("a page said to be listed: want its title seen and its text closed")
		}
		// That app's second try finds a page made before this, however it is listed.
		delete(in, "hidden")
		if again := str(s.must(s.owner, "POST", "/api/v1/artifacts/pages", in), "artifact_id"); again != listed {
			t.Errorf("a second try made %s, want %s", again, listed)
		}
	})
}
