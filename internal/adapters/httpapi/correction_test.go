package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A request for changes on one block, then a corrected verdict: both reach
// the agent, and only the owner can send either.
func TestCorrectedReviewOverHTTP(t *testing.T) {
	h, owner, agent, _ := libraryHarness(t)
	page := media.FileRef{SHA256: sha("page"), Size: 4, Type: media.TypeHTML, Name: "page.html"}
	var out spec.ShowOutput
	h.mustCall(t, "POST", "/api/v1/posts", agent, spec.ShowInput{Title: "Checkout", NewThread: true, RetryID: "rv", Review: true,
		Attachments: []spec.Attachment{{File: &page}}}, &out)
	path := "/api/v1/questions/" + out.QuestionID + "/answer"
	first := spec.AnswerInput{Verdict: spec.VerdictRequestChanges, Text: "bigger", PostID: out.PostID, Spot: &spec.Spot{Quote: "Pay"}}
	h.mustCall(t, "POST", path, owner, first, nil)
	var got spec.ResponsesOutput
	h.mustCall(t, "GET", "/api/v1/responses", agent, nil, &got)
	if len(got.Items) != 1 || got.Items[0].Spot == nil || got.Items[0].Spot.Quote != "Pay" || got.Items[0].Correction {
		t.Fatalf("the request for changes: %+v", got.Items)
	}
	h.mustCall(t, "POST", "/api/v1/responses/ack", agent, spec.AckInput{Cursor: got.Cursor}, nil)
	fix := spec.AnswerInput{Verdict: spec.VerdictApprove, PostID: out.PostID, Again: true}
	if code, _ := h.call(t, "POST", path, agent, fix, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
		t.Fatalf("an agent answered for the owner: %d", code)
	}
	h.mustCall(t, "POST", path, owner, fix, nil)
	h.mustCall(t, "GET", "/api/v1/responses", agent, nil, &got)
	if len(got.Items) != 1 || !got.Items[0].Correction || got.Items[0].Verdict != spec.VerdictApprove {
		t.Fatalf("the correction: %+v", got.Items)
	}
	var v spec.ThreadView
	h.mustCall(t, "GET", "/api/v1/threads/"+out.ThreadID, owner, nil, &v)
	if len(v.Replies) != 2 || v.Replies[0].Spot == nil || !v.Replies[1].Correction || v.Thread.Status != spec.ThreadApproved {
		t.Fatalf("the app's view: %+v", v)
	}
}

// The owner sees how many sessions can read an artifact, and the count drops
// when one ends; agents can't ask.
func TestReadersOverHTTP(t *testing.T) {
	s := newUploadServer(t)
	var up spec.PublishOutput
	s.h.mustCall(t, "POST", "/api/v1/artifacts/uploads", s.owner, spec.UploadArtifactInput{Files: []media.FileRef{s.pdf}}, &up)
	path := "/api/v1/artifacts/" + up.ArtifactID + "/access"
	count := func() (int, int) {
		var acc spec.ArtifactAccess
		var set spec.AccessSettings
		s.h.mustCall(t, "GET", path, s.owner, nil, &acc)
		s.h.mustCall(t, "GET", "/api/v1/access", s.owner, nil, &set)
		return acc.Readers, set.NewReaders
	}
	if one, fresh := count(); one != 1 || fresh != 1 {
		t.Fatalf("at Everything the one session reads both: %d %d", one, fresh)
	}
	if code, _ := s.h.call(t, "GET", path, s.agent, nil, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
		t.Fatalf("an agent counted the readers: %d", code)
	}
	var list spec.SessionList
	s.h.mustCall(t, "GET", "/api/v1/sessions", s.owner, nil, &list)
	s.h.mustCall(t, "DELETE", "/api/v1/sessions/"+list.Sessions[0].ID, s.owner, nil, nil)
	if one, fresh := count(); one != 0 || fresh != 0 {
		t.Fatalf("an ended session still counts: %d %d", one, fresh)
	}
}
