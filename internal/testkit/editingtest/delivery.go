package editingtest

// The author of a version and the asker about that version can differ.
// Compare what the owner was told with what each inbox actually received.

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

type receipt struct {
	Reply string
	To    struct {
		Session string `json:"session_id"`
	}
}

func (r receipt) check(t *testing.T, who client) {
	t.Helper()
	if r.Reply == "" || r.To.Session != who.session {
		t.Errorf("receipt %+v, want a reply for %s", r, who.session)
	}
}

func (c client) inbox(t *testing.T, ids ...string) spec.ResponsesOutput {
	t.Helper()
	var got spec.ResponsesOutput
	c.call(t, "GET", "responses", nil, &got)
	if len(got.Items) != len(ids) {
		t.Fatalf("session %s: want replies %v, got %+v", c.session, ids, got.Items)
	}
	for i, id := range ids {
		if got.Items[i].ID != id {
			t.Fatalf("session %s: reply %d = %s, want %s", c.session, i, got.Items[i].ID, id)
		}
	}
	return got
}

func reviewReplaced(t *testing.T, d *desk) {
	in := note("", "first review", 0)
	in["review"] = true
	var first, second spec.ShowOutput
	d.maker.call(t, "POST", "posts", in, &first)
	d.allow(t, first.ThreadID)
	var plain spec.AskOutput
	d.maker.call(t, "POST", "questions", spec.AskInput{PostID: first.PostID, Text: "Which day?", RetryID: "day"}, &plain)
	d.editor.call(t, "POST", "posts", note(first.ThreadID, "revision", 1), &second)
	wait := func(id string) spec.WaitOutput {
		t.Helper()
		var got spec.WaitOutput
		d.maker.call(t, "GET", "questions/"+id+"/wait?timeout=0", nil, &got)
		return got
	}
	if got := wait(first.QuestionID); got.Status != spec.QuestionReplaced || got.ReplacedBy != second.PostID {
		t.Errorf("maker still waiting for review after %s: %+v", second.PostID, got)
	}
	if got := wait(plain.QuestionID); got.Status != spec.QuestionOpen {
		t.Errorf("a plain question should stay open: %+v", got)
	}
}

func redirectedAnswer(t *testing.T, d *desk) {
	first := d.share(t)
	var q spec.AskOutput
	d.maker.call(t, "POST", "questions", spec.AskInput{PostID: first.PostID, Text: "Which title?", RetryID: "title"}, &q)
	path := "questions/" + q.QuestionID + "/answer"
	var sent, fixed receipt
	d.owner.call(t, "POST", path, fields{"text": "Orchard", "session_id": d.editor.session}, &sent)
	sent.check(t, d.editor)
	d.maker.inbox(t)
	got := d.editor.inbox(t, sent.Reply)
	d.editor.call(t, "POST", "responses/ack", spec.AckInput{Cursor: got.Cursor}, nil)
	d.owner.call(t, "POST", path, spec.AnswerInput{Text: "Garden", Again: true}, &fixed)
	fixed.check(t, d.editor)
	d.editor.inbox(t, fixed.Reply)
	d.maker.inbox(t)

	// The first answer is history for the maker. The correction is still pending.
	var read struct {
		Decisions []struct {
			ID, Text string
			Mine     bool
		}
	}
	d.maker.call(t, "GET", "artifacts/"+first.ThreadID, nil, &read)
	if len(read.Decisions) != 1 || read.Decisions[0].ID != sent.Reply || read.Decisions[0].Text != "Orchard" || read.Decisions[0].Mine {
		t.Errorf("maker history while correction waits: %+v", read.Decisions)
	}
}

func differentAsker(t *testing.T, d *desk) {
	first := d.share(t)
	var q spec.AskOutput
	d.editor.call(t, "POST", "questions", spec.AskInput{ThreadID: first.ThreadID, PostID: first.PostID,
		Text: "Which day?", RetryID: "day"}, &q)
	path := "questions/" + q.QuestionID + "/answer"
	var answer, comment, correction receipt
	d.owner.call(t, "POST", path, spec.AnswerInput{Text: "Monday"}, &answer)
	answer.check(t, d.editor)
	d.owner.call(t, "POST", "replies", spec.ReplyInput{PostID: first.PostID, Kind: spec.ReplyNote, Text: "Nice work"}, &comment)
	comment.check(t, d.maker)
	got := d.editor.inbox(t, answer.Reply)
	d.editor.call(t, "POST", "responses/ack", spec.AckInput{Cursor: got.Cursor}, nil)
	d.owner.call(t, "POST", path, spec.AnswerInput{Text: "Tuesday", Again: true}, &correction)
	correction.check(t, d.editor)
	got = d.editor.inbox(t, correction.Reply)
	if !got.Items[0].Correction || got.Items[0].Text != "Tuesday" {
		t.Errorf("expected corrected day: %+v", got.Items)
	}
	d.maker.inbox(t, comment.Reply)
}

func recipientRemoved(t *testing.T, d *desk) {
	var first, second spec.ShowOutput
	d.maker.call(t, "POST", "posts", note("", "start", 0), &first)
	grant := d.allow(t, first.ThreadID)
	d.editor.call(t, "POST", "posts", note(first.ThreadID, "by the editor", 1), &second)
	comment := fields{"kind": spec.ReplyNote, "post_id": second.PostID, "text": "Keep this sentence"}
	d.owner.call(t, "DELETE", "grants/"+grant, nil, nil)
	if w := d.owner.send(t, "POST", "replies", comment); w.Code/100 != 4 {
		t.Errorf("the owner must choose a new recipient, got %d %s", w.Code, w.Body)
	}
	d.maker.inbox(t)
	d.editor.inbox(t)
	comment["session_id"] = d.maker.session
	var sent receipt
	d.owner.call(t, "POST", "replies", comment, &sent)
	sent.check(t, d.maker)
	if got := d.maker.inbox(t, sent.Reply); got.Items[0].Text != comment["text"] {
		t.Errorf("replacement got %+v", got.Items)
	}
}

func makerHandoff(t *testing.T, d *desk) {
	first := d.share(t)
	var second spec.ShowOutput
	d.editor.call(t, "POST", "posts", note(first.ThreadID, "on laptop", 1), &second)
	comment := func(post, text string, who client) string {
		t.Helper()
		var out receipt
		d.owner.call(t, "POST", "replies", spec.ReplyInput{PostID: post, Kind: spec.ReplyNote, Text: text}, &out)
		out.check(t, who)
		return out.Reply
	}
	forEditor := comment(second.PostID, "laptop note", d.editor)
	forMaker := comment(first.PostID, "desk note", d.maker)

	// After /clear even a fresh grant must not move either pending note.
	d.env.Clock.Advance(pastHandoffWindow)
	resumed := d.agent(t, d.machine, "after-clear")
	resumed.checkOpen(t, first.ThreadID, 2, false)
	d.owner.call(t, "POST", "grants", fields{"artifact_id": first.ThreadID, "scope": "session",
		"subject_id": resumed.session, "can_edit": true}, nil)
	resumed.call(t, "POST", "posts", note(first.ThreadID, "back at desk", 2), nil)
	resumed.inbox(t)
	d.editor.inbox(t, forEditor)
	d.maker.inbox(t, forMaker)
}
