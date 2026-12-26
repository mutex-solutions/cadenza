package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A no is told to a waiting agent once Undo is over, which is no event: the
// held call reads the state again by itself.
func TestHeldCallReadsItsStateAgain(t *testing.T) {
	e := testkit.New(t)
	key, _ := e.Session(t, e.Machine(t, "vm0"), "agent-1")
	a := New(Deps{Access: e.Access, Bus: eventlog.NewBus(0), Clock: kernel.SystemClock{}})
	if a.shareRecheck != sharingdomain.UndoWindow {
		t.Fatalf("share requests are read again after %v, want %v", a.shareRecheck, sharingdomain.UndoWindow)
	}
	reads := 0
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/?timeout=10", nil)
	r.Header.Set("Authorization", "Bearer "+key)
	err := a.holdUntilDecided(w, r, "o_1", held{kind: "k", id: "pr_1", recheck: time.Millisecond},
		func(context.Context) (any, bool, error) {
			reads++
			return map[string]string{"status": "denied"}, reads < 3, nil
		})
	if err != nil || reads != 3 || !strings.Contains(w.Body.String(), "denied") {
		t.Fatalf("%d reads, %q %v", reads, w.Body.String(), err)
	}
}

// undoEnds is a clock on which Undo is over after its first reading.
type undoEnds struct {
	at    time.Time
	reads int
}

func (c *undoEnds) Now() time.Time {
	c.reads++
	if c.reads == 1 {
		return c.at
	}
	return c.at.Add(sharingdomain.UndoWindow)
}

// The held call of `cadenza wait pr_…` tells a no when Undo is over, long
// before its timeout and without another event.
func TestHeldShareWaitTellsTheNoOnceUndoIsOver(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	key, actor := e.Session(t, e.Machine(t, "vm0"), "agent-1")
	now := e.Clock.Now()
	post, err := e.Library.Show(t.Context(), actor, library.ShowInput{Title: "Plan", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"x"}`)}}})
	if err != nil {
		t.Fatal(err)
	}
	req := &sharingdomain.PublishRequest{ID: "pr_1", Owner: owner, SessionID: actor.SessionID, MachineID: actor.MachineID, Agent: actor.Agent,
		ArtifactID: post.ThreadID, Dest: sharingdomain.DestPerson, To: "@mai", Status: sharingdomain.RequestOpen, CreatedAt: now}
	if err := e.Store.Sharing().InTx(t.Context(), func(r sharing.Repo) error { return r.CreatePublishRequest(t.Context(), req) }); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Sharing.DecidePublish(t.Context(), owner, req.ID, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny, Version: 0}); err != nil {
		t.Fatal(err)
	}
	clock := &undoEnds{at: now}
	a := New(Deps{Access: e.Access, Bus: e.Bus, Clock: kernel.SystemClock{}, Sharing: sharing.NewService(sharing.Deps{Store: e.Store.Sharing(), Artifacts: e.Library, Clock: clock})})
	a.shareRecheck = time.Millisecond
	// The client leaves long before the timeout, so a call that only answers then fails here.
	ctx, leave := context.WithTimeout(t.Context(), 10*time.Second)
	defer leave()
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/?timeout=50", nil)
	r.SetPathValue("id", req.ID)
	r.Header.Set("Authorization", "Bearer "+key)
	w := httptest.NewRecorder()
	err = a.shareWait(w, r, &accessdomain.Principal{Role: accessdomain.RoleSession, Owner: owner, SessionID: actor.SessionID, MachineID: actor.MachineID, Agent: actor.Agent})
	if err != nil || clock.reads != 2 || !strings.Contains(w.Body.String(), `"`+spec.ShareDenied+`"`) {
		t.Fatalf("after %d reads the agent heard %q %v, want denied", clock.reads, w.Body.String(), err)
	}
}
