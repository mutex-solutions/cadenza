package editingtest

// An agent that may edit its human's own note saves its text and comments on it
// with the calls for shared work.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// ownersNote is a note of the owner's own with one version, "first".
func (d *desk) ownersNote(t *testing.T) string {
	t.Helper()
	var draft spec.DraftOutput
	d.owner.call(t, "POST", "drafts", fields{"title": "Plan", "body": "first", "revision": 0, "live": true, "only_you": false}, &draft)
	var out spec.PublishOutput
	d.owner.call(t, "POST", "drafts/"+draft.ID+"/publish?keep=true&revision=1", nil, &out)
	return out.ArtifactID
}

func (c client) saves(t *testing.T, id string, base int, body string) *httptest.ResponseRecorder {
	t.Helper()
	return c.send(t, "POST", "shared-artifacts/"+id+"/note", fields{"base_version": base, "body": body})
}

func (c client) comments(t *testing.T, id, text string) *httptest.ResponseRecorder {
	t.Helper()
	return c.send(t, "POST", "shared-artifacts/"+id+"/comments", fields{"text": text})
}

func wants(t *testing.T, what string, w *httptest.ResponseRecorder, code int) spec.ErrorBody {
	t.Helper()
	var out struct{ Error spec.ErrorBody }
	if w.Code != code {
		t.Errorf("%s: %d %s, want %d", what, w.Code, w.Body, code)
	}
	if code >= 400 {
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Error.Message == "" {
			t.Fatalf("%s: no reason: %v %s", what, err, w.Body)
		}
	}
	return out.Error
}

func (d *desk) view(t *testing.T, id string) spec.ThreadView {
	t.Helper()
	var v spec.ThreadView
	d.owner.call(t, "GET", "threads/"+id, nil, &v)
	return v
}

func (d *desk) advance(by time.Duration) { d.env.Clock.Advance(by) }

func ownNoteSaved(t *testing.T, d *desk) {
	id := d.ownersNote(t)
	d.allow(t, id)
	w := d.editor.saves(t, id, 1, "second")
	wants(t, "a save", w, http.StatusOK)
	var saved spec.NoteSaved
	if err := json.Unmarshal(w.Body.Bytes(), &saved); err != nil || saved.Version != 2 || saved.ArtifactID != id || saved.PostID == "" {
		t.Fatalf("%v %s", err, w.Body)
	}
	wants(t, "the same save again", d.editor.saves(t, id, 1, "second"), http.StatusOK)
	e := wants(t, "a save from an old version", d.editor.saves(t, id, 1, "third"), http.StatusConflict)
	if e.Reason != kernel.ReasonStale || !strings.Contains(e.Fix, "cadenza open "+id) || !strings.Contains(e.Message, "version 2") {
		t.Errorf("old version: %+v", e)
	}
	v := d.view(t, id)
	if len(v.Posts) != 2 || v.Posts[1].Summary != "second" || v.Posts[1].Title != "Plan" || v.Posts[1].MadeBy == nil ||
		v.Posts[1].MadeBy.SessionID != d.editor.session || v.Thread.Status != spec.ThreadActive {
		t.Fatalf("saved: %+v", v)
	}
	ownNoteSavedAfterTheOwner(t, d, v)
}

// What the owner wrote since version 2 is a version of its own first.
func ownNoteSavedAfterTheOwner(t *testing.T, d *desk, v spec.ThreadView) {
	t.Helper()
	id := v.Thread.ID
	d.owner.call(t, "POST", "drafts", fields{"id": v.Draft.ID, "artifact_id": id, "title": "Plan", "body": "the owner's", "revision": v.Draft.Revision,
		"base_version": 2, "live": true}, nil)
	e := wants(t, "a save over the owner's text", d.editor.saves(t, id, 2, "third"), http.StatusConflict)
	if e.Reason != kernel.ReasonStale || !strings.Contains(e.Message, "your human") {
		t.Errorf("the owner wrote: %+v", e)
	}
	wants(t, "a save from the owner's text", d.editor.saves(t, id, 3, "the owner's, third"), http.StatusOK)
	if v = d.view(t, id); len(v.Posts) != 4 || v.Posts[2].Summary != "the owner's" || v.Posts[3].Summary != "the owner's, third" || v.Draft.Dirty {
		t.Fatalf("both texts: %+v", v)
	}
}

// Of two agents that save from the same version at once, one is refused.
func ownNoteRace(t *testing.T, d *desk) {
	id := d.ownersNote(t)
	d.allow(t, id)
	d.owner.call(t, "POST", "grants", fields{"artifact_id": id, "scope": "session", "subject_id": d.maker.session, "can_edit": true}, nil)
	saves := []func() *httptest.ResponseRecorder{
		d.editor.prepare(t, "POST", "shared-artifacts/"+id+"/note", fields{"base_version": 1, "body": "the editor's"}),
		d.maker.prepare(t, "POST", "shared-artifacts/"+id+"/note", fields{"base_version": 1, "body": "the maker's"}),
	}
	start, codes := make(chan struct{}), make(chan int, len(saves))
	for _, save := range saves {
		go func() { <-start; codes <- save().Code }()
	}
	close(start)
	if a, b := <-codes, <-codes; min(a, b) != http.StatusOK || max(a, b) != http.StatusConflict {
		t.Errorf("two saves at once: %d and %d", a, b)
	}
	if v := d.view(t, id); len(v.Posts) != 2 {
		t.Errorf("%d versions, want 2", len(v.Posts))
	}
}

func ownNoteCommented(t *testing.T, d *desk) {
	id := d.ownersNote(t)
	d.allow(t, id)
	d.owner.call(t, "POST", "threads/"+id+"/read", nil, nil)
	d.advance(time.Second)
	w := d.editor.comments(t, id, "Is @bao coming?")
	wants(t, "a comment", w, http.StatusCreated)
	v := d.view(t, id)
	if len(v.Replies) != 1 || v.Replies[0].To != nil || !strings.HasSuffix(v.Replies[0].Text, " commented: Is @bao coming?") || strings.HasPrefix(v.Replies[0].Text, " ") {
		t.Fatalf("an app that shows no authors: %+v", v.Replies)
	}
	var trace spec.Trace
	d.owner.call(t, "GET", "artifacts/"+id+"/trace", nil, &trace)
	if l := trace.Lines[0]; l.Action != "commented" || l.ByKind != "agent" || l.Version != 1 {
		t.Errorf("trace: %+v", l)
	}
	var list spec.LibraryPage
	d.owner.call(t, "GET", "library", nil, &list)
	if len(list.Items) != 1 || !list.Items[0].Unread {
		t.Errorf("the comment is no news to the owner: %+v", list.Items)
	}
	// Nobody gets it as the owner's word, also not another agent of the owner.
	d.owner.call(t, "POST", "grants", fields{"artifact_id": id, "scope": "session", "subject_id": d.maker.session, "can_edit": true}, nil)
	for _, c := range []client{d.editor, d.maker} {
		c.inbox(t)
		if got := c.send(t, "GET", "artifacts/"+id, nil).Body.String(); strings.Contains(got, "coming?") {
			t.Errorf("an agent reads the comment with the note: %s", got)
		}
	}
}

// What an agent may not edit stays missing for it, in the words for an id
// nobody has, whatever else is wrong with the call.
func ownNoteOutOfReach(t *testing.T, d *desk) {
	id := d.ownersNote(t)
	const nobodys = "t_nobodyhasthis"
	missing := func(why string, c client) {
		t.Helper()
		for what, try := range map[string]func(id string) *httptest.ResponseRecorder{
			"save":           func(id string) *httptest.ResponseRecorder { return c.saves(t, id, 1, "mine") },
			"save the same":  func(id string) *httptest.ResponseRecorder { return c.saves(t, id, 1, "first") },
			"save too early": func(id string) *httptest.ResponseRecorder { return c.saves(t, id, 9, "mine") },
			"comment":        func(id string) *httptest.ResponseRecorder { return c.comments(t, id, "Hi") },
		} {
			got, want := wants(t, why+", "+what, try(id), http.StatusNotFound), wants(t, "nobody's", try(nobodys), http.StatusNotFound)
			if strings.ReplaceAll(got.Message, id, nobodys) != want.Message || got.Fix != want.Fix || got.Reason != want.Reason {
				t.Errorf("%s, %s: %+v, of an id nobody has %+v", why, what, got, want)
			}
		}
	}
	for level := spec.LevelOwnWork; level <= spec.LevelEverything; level++ {
		d.owner.call(t, "POST", "access/level", spec.AccessLevelInput{Level: level}, nil)
		missing("it may read at most", d.editor)
	}
	grant := d.allow(t, id)
	missing("another session was let in", d.maker)
	missing("another session on its computer", d.agent(t, d.laptop, "editor-2"))
	for _, c := range []client{d.owner, {handler: d.owner.handler, token: d.laptop}} {
		if w := c.saves(t, id, 1, "mine"); w.Code != http.StatusForbidden {
			t.Errorf("a key that is no session: %d %s", w.Code, w.Body)
		}
	}
	d.owner.call(t, "POST", "threads/"+id+"/status", spec.ThreadStatusInput{Status: spec.ThreadArchived}, nil)
	wants(t, "archived", d.editor.saves(t, id, 1, "mine"), http.StatusConflict)
	d.owner.call(t, "POST", "threads/"+id+"/status", spec.ThreadStatusInput{Status: spec.ThreadActive}, nil)
	wants(t, "archived no more", d.editor.saves(t, id, 1, "mine"), http.StatusOK)
	d.owner.call(t, "DELETE", "grants/"+grant, nil, nil)
	missing("editing was taken away", d.editor)
	if v := d.view(t, id); len(v.Posts) != 2 || len(v.Replies) != 0 {
		t.Fatalf("%+v", v)
	}

	// Work that is no note says so, only to who may edit it.
	work := d.share(t).ThreadID
	for what, w := range map[string]*httptest.ResponseRecorder{"save": d.editor.saves(t, work, 1, "x"), "comment": d.editor.comments(t, work, "x")} {
		if e := wants(t, what+" on an agent's work", w, http.StatusForbidden); !strings.Contains(e.Fix, "cadenza post --artifact "+work) {
			t.Errorf("%+v", e)
		}
	}
}
