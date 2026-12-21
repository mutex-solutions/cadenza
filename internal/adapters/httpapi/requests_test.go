package httpapi_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Waiting on an access request returns as soon as the owner answers. (The
// answer is a no: allowing checks the session through the access service
// outside the transaction, which in-memory SQLite's one connection can't
// serve; the e2e test allows through file storage.)
func TestAccessRequestWaitReturnsOnTheAnswer(t *testing.T) {
	h := newHarness(t)
	owner, ownerToken := h.Owner(t)
	_, author := h.Session(t, h.Machine(t, "vm0"), "author")
	askerKey, _ := h.Session(t, h.Machine(t, "macbook"), "asker")
	ref := h.UploadAs(t, author, "shot.webp", media.TypeWebP, []byte("pixels"))
	show, err := h.Library.Show(context.Background(), author, library.ShowInput{Title: "Checkout", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	var req spec.OpenRequestOutput
	h.mustCall(t, "POST", "/api/v1/artifacts/"+show.ThreadID+"/request", askerKey, spec.OpenRequestInput{Reason: "style"}, &req)
	var now spec.OpenRequestOutput
	h.mustCall(t, "GET", "/api/v1/access-requests/"+req.RequestID+"/wait?timeout=0", askerKey, nil, &now)
	if now.Status != spec.OpenWaiting {
		t.Fatalf("timeout=0 answers at once: %+v", now)
	}
	got := make(chan spec.OpenRequestOutput, 1)
	go func() {
		var w spec.OpenRequestOutput
		h.mustCall(t, "GET", "/api/v1/access-requests/"+req.RequestID+"/wait?timeout=10", askerKey, nil, &w)
		got <- w
	}()
	time.Sleep(100 * time.Millisecond) // let the wait start
	if err := h.Permission.DecideRequest(context.Background(), owner, req.RequestID, spec.DecisionDeny); err != nil {
		t.Fatal(err)
	}
	select {
	case w := <-got:
		if w.Status != spec.OpenDenied {
			t.Fatalf("%+v", w)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the wait did not return on the answer")
	}
	// The no stands: asking again answers it, with no new request.
	var again spec.OpenRequestOutput
	h.mustCall(t, "POST", "/api/v1/artifacts/"+show.ThreadID+"/request", askerKey, spec.OpenRequestInput{Reason: "please"}, &again)
	if again.Status != spec.OpenDenied || again.RequestID != req.RequestID {
		t.Fatalf("asking again after a no: %+v", again)
	}
	if code, _ := h.call(t, "POST", "/api/v1/replies/r_missing/take-back", ownerToken, nil, nil); code != http.StatusNotFound {
		t.Fatalf("taking back a missing reply: %d", code)
	}
}
