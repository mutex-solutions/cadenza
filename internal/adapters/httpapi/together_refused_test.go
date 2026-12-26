package httpapi_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Apps take a refused put back that names the artifact and gives no reason for
// "something newer was added". That the owner is writing is something else.
func TestAnAppTellsTheOwnerIsWritingFromANewerVersion(t *testing.T) {
	w := newTogether(t)
	note, _ := w.sharedNote(t, w.anaToken, "Trip")
	w.place(t, w.ana, note, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	save := func(base int, body string) (d spec.DraftOutput) {
		w.mustCall(t, "POST", "/api/v1/drafts", w.anaToken, spec.DraftInput{ArtifactID: note, BaseVersion: base, Title: "Trip", Body: body, Live: true, Revision: new(int64)}, &d)
		return d
	}
	d := save(1, "two")
	w.mustCall(t, "POST", "/api/v1/drafts/"+d.ID+"/publish?revision="+strconv.FormatInt(d.Revision, 10), w.anaToken, nil, nil)
	save(2, "writing")
	code, e := w.call(t, "POST", "/api/v1/artifacts/"+note+"/put-back", w.maiToken, spec.PutBackInput{Version: 1, BaseVersion: 2}, nil)
	if code != 409 || e.ArtifactID != "" && e.Reason == "" {
		t.Errorf("an app reads this as a newer version: %d %+v", code, e)
	}
}

// Only a verdict carries one: kept with a note it would tell the agent to go
// on, ring the owner's phone and stand in the trace as an approval.
func TestOnlyAVerdictCarriesOne(t *testing.T) {
	w := newTogether(t)
	x := w.edits(t, w.work(t, true))
	before, err := w.Store.Library().ListReplies(t.Context(), w.ana, x.page)
	w.must(t, err)
	for _, kind := range []string{spec.ReplyNote, spec.ReplyComment, spec.ReplySketch} {
		for _, token := range []string{w.maiToken, w.anaToken} {
			in := spec.ReplyInput{PostID: x.post, Kind: kind, Text: "nice", Spot: &spec.Spot{Quote: "two"}, Verdict: spec.VerdictApprove}
			if code, e := w.call(t, "POST", "/api/v1/replies", token, in, nil); code != 400 {
				t.Errorf("a %s that approves: %d %+v", kind, code, e)
			}
		}
	}
	after, err := w.Store.Library().ListReplies(t.Context(), w.ana, x.page)
	w.must(t, err)
	if len(after) != len(before) {
		t.Errorf("%d replies, want %d", len(after), len(before))
	}
}

// A comment another send brought already is no news: what the owner read stays
// read. One new comment beside it is.
func TestACommentSentAgainIsNoNews(t *testing.T) {
	w := newTogether(t)
	x := w.edits(t, w.work(t, false))
	comment := func(id string) spec.QueuedComment {
		return spec.QueuedComment{PostID: x.post, Kind: spec.ReplyNote, Text: "nice " + id, SendID: id}
	}
	for _, c := range []struct {
		send   string
		with   []spec.QueuedComment
		unread bool
	}{
		{"send-0001", []spec.QueuedComment{comment("comment-1")}, true},
		{"send-0002", []spec.QueuedComment{comment("comment-1")}, false},
		{"send-0003", []spec.QueuedComment{comment("comment-1"), comment("comment-2")}, true},
	} {
		w.mustCall(t, "POST", "/api/v1/threads/"+x.page+"/read", w.anaToken, nil, nil)
		w.Clock.Advance(time.Minute)
		w.mustCall(t, "POST", "/api/v1/threads/"+x.page+"/answers", w.maiToken, spec.SendAnswersInput{SendID: c.send, Comments: c.with}, nil)
		if _, v, _ := w.view(t, x.page, w.anaToken, spec.ShowsAuthors); v.Thread.Unread != c.unread {
			t.Errorf("after %s unread is %v", c.send, v.Thread.Unread)
		}
	}
}
