package editingtest

// Compare the owner's changes with what open and the next edit report.

import (
	"net/http"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The previous CLI could continue another session's work after ten idle minutes.
const pastHandoffWindow = 11 * time.Minute

func (c client) checkOpen(t *testing.T, id string, version int, edit bool) {
	t.Helper()
	var got struct {
		Version int
		CanEdit bool `json:"can_edit"`
	}
	c.call(t, "GET", "artifacts/"+id, nil, &got)
	if got.Version != version || got.CanEdit != edit {
		t.Errorf("open: %+v, want v%d, can_edit=%t", got, version, edit)
	}
}

func makerAfterClear(t *testing.T, d *desk) {
	var first spec.ShowOutput
	d.maker.call(t, "POST", "posts", note("", "original", 0), &first)
	d.env.Clock.Advance(pastHandoffWindow)
	next := d.agent(t, d.machine, "after-clear")
	next.checkOpen(t, first.ThreadID, 1, false)
	w := next.send(t, "POST", "posts", note(first.ThreadID, "resume from old CLI", 0))
	if w.Code != http.StatusForbidden {
		t.Errorf("the new session should be asked to request editing: %d %s", w.Code, w.Body)
	}
	d.maker.checkOpen(t, first.ThreadID, 1, true)
}

func invitedAfterClear(t *testing.T, d *desk) {
	id := d.share(t).ThreadID
	d.editor.call(t, "POST", "posts", note(id, "laptop draft", 1), nil)
	d.env.Clock.Advance(pastHandoffWindow)
	next := d.agent(t, d.laptop, "new-session")
	var ask struct {
		Status, Wants string
		ID            string `json:"request_id"`
	}
	next.call(t, "POST", "artifacts/"+id+"/request", fields{"edit": true}, &ask)
	if ask.Status != spec.OpenWaiting || ask.ID == "" || ask.Wants != "edit" {
		t.Fatalf("a new laptop session must ask again: %+v", ask)
	}
	// Allow on an older phone means reading on this computer.
	d.owner.call(t, "POST", "access-requests/"+ask.ID+"/decide", fields{"decision": "allow"}, nil)
	next.checkOpen(t, id, 2, false)
	var outcome spec.OpenRequestOutput
	next.call(t, "GET", "access-requests/"+ask.ID+"/wait?timeout=0", nil, &outcome)
	if outcome.Status != spec.OpenReadable {
		t.Errorf("old Allow: %s, want readable", outcome.Status)
	}
}

func hiddenAndArchived(t *testing.T, d *desk) {
	id := d.share(t).ThreadID
	d.owner.call(t, "POST", "artifacts/"+id+"/access", spec.ArtifactAccessInput{Rule: spec.RuleOwnerOnly, Hidden: true}, nil)
	d.editor.checkOpen(t, id, 1, true)
	d.editor.call(t, "POST", "posts", note(id, "invited edit", 1), nil)
	status := "threads/" + id + "/status"
	d.owner.call(t, "POST", status, spec.ThreadStatusInput{Status: spec.ThreadArchived}, nil)
	next := note(id, "waiting edit", 2)
	w := d.editor.send(t, "POST", "posts", next)
	switch w.Code {
	case http.StatusForbidden, http.StatusNotFound, http.StatusConflict:
	default:
		t.Errorf("posting while archived: %d %s", w.Code, w.Body)
	}
	var view spec.ThreadView
	d.owner.call(t, "GET", "threads/"+id, nil, &view)
	if len(view.Posts) != 2 || view.Thread.Status != spec.ThreadArchived {
		t.Fatalf("archived work changed: %d versions, status %s", len(view.Posts), view.Thread.Status)
	}
	d.owner.call(t, "POST", status, spec.ThreadStatusInput{Status: spec.ThreadActive}, nil)
	d.editor.call(t, "POST", "posts", next, nil)
	d.editor.checkOpen(t, id, 3, true)
}

func removeEditor(t *testing.T, d *desk) {
	d.owner.call(t, "POST", "access/level", spec.AccessLevelInput{Level: spec.LevelAllAgents}, nil)
	var first spec.ShowOutput
	d.maker.call(t, "POST", "posts", note("", "start", 0), &first)
	id := first.ThreadID
	grant := d.allow(t, id)
	d.editor.call(t, "POST", "posts", note(id, "written together", 1), nil)
	d.editor.checkOpen(t, id, 2, true)
	d.owner.call(t, "DELETE", "grants/"+grant, nil, nil)
	d.editor.checkOpen(t, id, 2, false)
	w := d.editor.send(t, "POST", "posts", note(id, "next version", 2))
	if w.Code != http.StatusForbidden {
		t.Errorf("after removal: %d %s, want view only", w.Code, w.Body)
	}
	d.maker.checkOpen(t, id, 2, true)
	var view struct {
		Posts []struct {
			By struct {
				Session string `json:"session_id"`
			} `json:"made_by"`
		}
	}
	d.owner.call(t, "GET", "threads/"+id, nil, &view)
	if len(view.Posts) != 2 || view.Posts[1].By.Session != d.editor.session {
		t.Errorf("removing an editor must leave the signed version: %+v", view.Posts)
	}
}
