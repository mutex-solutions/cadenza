package httpapi_test

// Undoing a delete over HTTP: what the apps rely on, who may call it, and
// what an agent waiting on the artifact is told.

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestUndoDeleteOverHTTP(t *testing.T) {
	h, owner, agent, made := libraryHarness(t)
	path := "/api/v1/artifacts/" + made[0]
	var out spec.DeleteArtifactOutput
	h.mustCall(t, "DELETE", path, owner, nil, &out)
	if out.RestoreDays != spec.DeleteGraceDays {
		t.Fatalf("the delete doesn't say it can be undone: %+v", out)
	}
	if code, _ := h.call(t, "GET", "/api/v1/threads/"+made[0], owner, nil, nil); code != http.StatusNotFound {
		t.Fatalf("the artifact is still there: %d", code)
	}
	if code, _ := h.call(t, "POST", path+"/restore", agent, nil, nil); code != http.StatusForbidden {
		t.Fatalf("an agent undid the owner's delete: %d", code)
	}
	h.mustCall(t, "POST", path+"/restore", owner, nil, nil)
	h.mustCall(t, "GET", "/api/v1/threads/"+made[0], owner, nil, nil)
	code, body := h.call(t, "POST", "/api/v1/artifacts/t_missing/restore", owner, nil, nil)
	if code != http.StatusNotFound || !strings.Contains(body.Fix, "7 days") {
		t.Fatalf("an unknown artifact: %d %+v", code, body)
	}
}

// Deleting an artifact with its copies over HTTP: an app learns from the
// version that the server can, and only the owner may.
func TestDeleteWithCopiesOverHTTP(t *testing.T) {
	h, owner, agent, made := libraryHarness(t)
	var v spec.Version
	h.mustCall(t, "GET", "/api/v1/version", "", nil, &v)
	if !slices.Contains(v.Features, spec.FeatureDeleteWithCopies) || !slices.Contains(v.Features, spec.FeatureUndoDeny) {
		t.Fatalf("the version doesn't name what the server can do: %v", v.Features)
	}
	path := "/api/v1/artifacts/" + made[0] + "/delete-with-copies"
	if code, _ := h.call(t, "POST", path, agent, nil, nil); code != http.StatusForbidden {
		t.Fatalf("an agent deleted the owner's artifact: %d", code)
	}
	var out spec.DeleteArtifactOutput
	h.mustCall(t, "POST", path, owner, nil, &out)
	if out.RestoreDays != spec.DeleteGraceDays || out.CopiesRemoved != 0 {
		t.Fatalf("deleted: %+v", out)
	}
	if code, _ := h.call(t, "GET", "/api/v1/threads/"+made[0], owner, nil, nil); code != http.StatusNotFound {
		t.Fatalf("the artifact is still there: %d", code)
	}
}

// A wait held while the owner deletes the artifact ends with what happened,
// not with "still open"; one held through a delete and its undo sees nothing.
func TestWaitThroughDeleteAndUndo(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	sk, _ := h.Session(t, h.Machine(t, "vm-03"), "s1")
	var ask spec.AskOutput
	h.mustCall(t, "POST", "/api/v1/questions", sk, spec.AskInput{Why: "reason", IfYes: "go on", IfNo: "stop", Title: "T", Text: "q?", RetryID: "q1"}, &ask)
	wait, artifact := "/api/v1/questions/"+ask.QuestionID+"/wait", "/api/v1/artifacts/"+ask.ThreadID
	type answer struct {
		code int
		out  spec.WaitOutput
		body spec.ErrorBody
	}
	hold := func(change func()) answer {
		held := make(chan answer, 1)
		subscribed := h.Bus.Stats().Subscribers
		go func() {
			var a answer
			a.code, a.body = h.call(t, "GET", wait+"?timeout=1", sk, nil, &a.out)
			held <- a
		}()
		for deadline := time.Now().Add(5 * time.Second); h.Bus.Stats().Subscribers == subscribed && time.Now().Before(deadline); {
			time.Sleep(time.Millisecond)
		}
		change()
		return <-held
	}
	undo := func() { h.mustCall(t, "POST", artifact+"/restore", owner, nil, nil) }
	remove := func() { h.mustCall(t, "DELETE", artifact, owner, nil, nil) }
	if a := hold(func() { remove(); undo() }); a.code != http.StatusOK || a.out.Status != spec.QuestionOpen {
		t.Fatalf("deleted and brought back: %+v", a)
	}
	a := hold(remove)
	if a.code != http.StatusNotFound || a.body.Reason != "deleted" || !strings.Contains(a.body.Message, "owner deleted the artifact") {
		t.Fatalf("deleted while waiting: %+v", a)
	}
	other, _ := h.Session(t, h.Machine(t, "vm-04"), "s2")
	if code, body := h.call(t, "GET", wait+"?timeout=0", other, nil, nil); code != http.StatusNotFound || body.Reason != "" || strings.Contains(body.Message, "deleted") {
		t.Fatalf("another agent learns about it: %d %+v", code, body)
	}
	undo()
	h.mustCall(t, "POST", "/api/v1/questions/"+ask.QuestionID+"/answer", owner, spec.AnswerInput{Text: "yes"}, nil)
	var w spec.WaitOutput
	h.mustCall(t, "GET", wait+"?timeout=0", sk, nil, &w)
	if w.Status != spec.QuestionAnswered || w.Answer == nil || w.Answer.Text != "yes" {
		t.Fatalf("answered after the undo: %+v", w)
	}
}
