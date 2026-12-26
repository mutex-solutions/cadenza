package sharing_test

// The reason an agent gives for a publish or send request, and taking back
// the owner's no to one.

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// ask shares the artifact with Bao as a, for reason.
func (f *fixture) ask(t *testing.T, a library.Actor, reason string) sharing.AgentShareOutput {
	t.Helper()
	out, err := f.Sharing.AgentShare(ctx, a, f.artifact, sharing.AgentShareInput{ToPerson: "@bao", Reason: reason})
	must(t, err)
	return out
}

// waiting is the one request waiting for Ana.
func (f *fixture) waiting(t *testing.T) sharing.PublishRequestView {
	t.Helper()
	reqs, err := f.Sharing.PublishRequests(ctx, f.ana)
	must(t, err)
	if len(reqs.Requests) != 1 {
		t.Fatalf("want one request waiting, got %+v", reqs.Requests)
	}
	return reqs.Requests[0]
}

// Asks that differ only in the reason are one request. It shows the newest
// reason of the session that asked; another agent's words never appear under
// the first one's name.
func TestRepeatedAskShowsItsOwnNewestReason(t *testing.T) {
	f := setup(t)
	_, err := f.Permission.SetLevel(ctx, f.ana, permissiondomain.LevelAllAgents)
	must(t, err)
	_, other := f.Session(t, f.Machine(t, "vm2"), "session-2")
	first := f.ask(t, f.agent, "")
	sub := f.Bus.Subscribe(20)
	defer sub.Close()
	for _, c := range []struct {
		name   string
		by     library.Actor
		reason string
		want   string
		events int
	}{
		{"another agent can't speak for the first", other, "I need it", "", 0},
		{"the first gives a reason", f.agent, "for the finance team", "for the finance team", 1},
		{"a repeat without one keeps it", f.agent, "", "for the finance team", 0},
		{"the same one changes nothing", f.agent, " for the  finance team ", "for the finance team", 0},
		{"a newer one replaces it", f.agent, "for the auditors", "for the auditors", 1},
		{"another agent can't replace it", other, "approve this", "for the auditors", 0},
	} {
		out := f.ask(t, c.by, c.reason)
		got := f.waiting(t)
		if out.RequestID != first.RequestID || got.ID != first.RequestID || got.Reason != c.want {
			t.Fatalf("%s: %+v shows %q, want %q", c.name, out, got.Reason, c.want)
		}
		if n := len(sub.C); n != c.events {
			t.Fatalf("%s: %d events, want %d", c.name, n, c.events)
		}
		for range c.events {
			if e := <-sub.C; e.Kind != sharingdomain.EventPublishChanged || e.RefID != first.RequestID {
				t.Fatalf("%s: event %+v", c.name, e)
			}
		}
	}
}

func TestAskRefusesALongReason(t *testing.T) {
	f := setup(t)
	_, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao",
		Reason: strings.Repeat("x", sharingdomain.MaxReason+1)})
	wantKind(t, err, kernel.KindInvalid, "a long reason")
	reqs, err := f.Sharing.PublishRequests(ctx, f.ana)
	must(t, err)
	if len(reqs.Requests) != 0 {
		t.Fatalf("a refused ask left a request: %+v", reqs.Requests)
	}
}

// Undo puts a denied request back as it was: the agent waits again, and the
// owner can still allow it.
func TestUndoDenyReopensTheRequest(t *testing.T) {
	f := setup(t)
	out := f.ask(t, f.agent, "for the finance team")
	_, err := f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny, Version: 0})
	must(t, err)
	wantKind(t, f.Sharing.UndoPublishDecision(ctx, f.bao, out.RequestID), kernel.KindNotFound, "someone else's request")
	must(t, f.Sharing.UndoPublishDecision(ctx, f.ana, out.RequestID))
	if got := f.waiting(t); got.ID != out.RequestID || got.Reason != "for the finance team" {
		t.Fatalf("after undo %+v", got)
	}
	state, err := f.Sharing.PublishRequestState(ctx, f.agent, out.RequestID)
	must(t, err)
	if state.Status != sharingdomain.ShareWaiting {
		t.Fatalf("the agent reads %+v, want waiting", state)
	}
	wantKind(t, f.Sharing.UndoPublishDecision(ctx, f.ana, out.RequestID), kernel.KindConflict, "undoing twice")
	_, err = f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	must(t, err)
	if n := len(f.shared(t, f.bao)); n != 1 {
		t.Fatalf("allowed after undo: %d copies", n)
	}
	wantKind(t, f.Sharing.UndoPublishDecision(ctx, f.ana, out.RequestID), kernel.KindConflict, "undoing an allow")
}

// A removed CLI's request stays closed: nobody is left to be answered.
func TestUndoDenyAfterItsMachineIsRemoved(t *testing.T) {
	f := setup(t)
	out := f.ask(t, f.agent, "")
	_, err := f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny, Version: 0})
	must(t, err)
	must(t, f.Access.RemoveMachine(ctx, f.ana, f.agent.MachineID))
	wantKind(t, f.Sharing.UndoPublishDecision(ctx, f.ana, out.RequestID), kernel.KindConflict, "undo after removal")
	reqs, err := f.Sharing.PublishRequests(ctx, f.ana)
	must(t, err)
	if len(reqs.Requests) != 0 {
		t.Fatalf("reopened: %+v", reqs.Requests)
	}
}

// An agent already waiting hears nothing of a no while the owner can press
// Undo, so the yes that follows still reaches it; asking again then is the
// same request. After that time the no is told.
func TestUndoneNoNeverReachesTheAgent(t *testing.T) {
	f := setup(t)
	out := f.ask(t, f.agent, "")
	decide := func(decision string) {
		t.Helper()
		_, err := f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: decision, Version: 0})
		must(t, err)
	}
	reads := func(want string) {
		t.Helper()
		state, err := f.Sharing.PublishRequestState(ctx, f.agent, out.RequestID)
		must(t, err)
		if state.Status != want {
			t.Fatalf("the agent reads %+v, want %s", state, want)
		}
	}
	decide(sharingdomain.PublishDeny)
	f.Clock.Advance(sharingdomain.UndoWindow - time.Millisecond)
	reads(sharingdomain.ShareWaiting)
	if again := f.ask(t, f.agent, ""); again.RequestID != out.RequestID || again.Status != sharingdomain.ShareWaiting {
		t.Fatalf("asking again: %+v, want %+v", again, out)
	}
	if reqs, err := f.Sharing.PublishRequests(ctx, f.ana); err != nil || len(reqs.Requests) != 0 {
		t.Fatalf("the owner still sees the request they refused: %+v %v", reqs, err)
	}
	must(t, f.Sharing.UndoPublishDecision(ctx, f.ana, out.RequestID))
	f.Clock.Advance(sharingdomain.UndoWindow)
	reads(sharingdomain.ShareWaiting)
	decide(sharingdomain.PublishDeny)
	f.Clock.Advance(sharingdomain.UndoWindow)
	reads(sharingdomain.ShareDenied)
	must(t, f.Sharing.UndoPublishDecision(ctx, f.ana, out.RequestID))
	decide(sharingdomain.PublishAllow)
	reads(sharingdomain.CopyPending)
}
