package sharing_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

var allowFirst = sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1}

// placesOnTeam are the two kinds of request an agent makes for the host Team.
var placesOnTeam = map[string]sharing.AgentShareInput{
	"a page": {To: "Team"}, "a copy for a person": {ToPerson: "@bao", Host: "Team"},
}

// asked is the request the agent makes for in, on a host where it has to ask.
func (f *fixture) asked(t *testing.T, home *sharing.Service, hostID string, in sharing.AgentShareInput) string {
	t.Helper()
	_, err := home.SetHost(ctx, f.ana, hostID, sharing.ShareHostSettings{AgentsMayPublish: new(false)})
	must(t, err)
	out, err := home.AgentShare(ctx, f.agent, f.artifact, in)
	must(t, err)
	if out.Status != sharingdomain.ShareWaiting {
		t.Fatalf("asked: %+v", out)
	}
	return out.RequestID
}

func nothingWaits(t *testing.T, f *fixture, home *sharing.Service) {
	t.Helper()
	list, err := home.PublishRequests(ctx, f.ana)
	must(t, err)
	if len(list.Requests) != 0 {
		t.Fatalf("still waiting: %+v", list.Requests)
	}
}

// Undo of a no given before the key changed opens nothing: an answer made for
// the connection before would go out over the new one. The no still counts.
func TestUndoAfterAnotherHostKeyOpensNothing(t *testing.T) {
	for name, in := range placesOnTeam {
		t.Run(name, func(t *testing.T) {
			f, home, w, host := twoServers(t)
			id := f.asked(t, home, host.ID, in)
			_, err := home.DecidePublish(ctx, f.ana, id, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny})
			must(t, err)
			now := f.anotherKey(t, home, host.ID)

			err = home.UndoPublishDecision(ctx, f.ana, id)
			wantKind(t, err, kernel.KindConflict, "undo after the key changed")
			if want := "this request can't be reopened: the connection it was for was replaced or removed (fix: share it yourself in Share)"; err.Error() != want {
				t.Fatalf("undo says %q, want %q", err, want)
			}
			nothingWaits(t, f, home)
			_, err = home.DecidePublish(ctx, f.ana, id, allowFirst)
			wantKind(t, err, kernel.KindConflict, "the yes from before")
			if len(w.sentIDs) != 0 {
				t.Fatal("it went out over the connection that took the place")
			}

			// Until the owner's no is final the agent hears that it waits, then the no,
			// also after the key changed once more.
			for range 2 {
				again, err := home.AgentShare(ctx, f.agent, f.artifact, in)
				must(t, err)
				if again.Status != sharingdomain.ShareWaiting {
					t.Fatalf("asked again at once: %+v", again)
				}
				wantKind(t, home.UndoPublishDecision(ctx, f.ana, again.RequestID), kernel.KindConflict, "undo of the no that moved along")
				nothingWaits(t, f, home)
				now = f.anotherKey(t, home, now.ID)
			}
			f.Clock.Advance(sharingdomain.UndoWindow)
			state, err := home.PublishRequestState(ctx, f.agent, id)
			must(t, err)
			if state.Status != sharingdomain.ShareDenied {
				t.Fatalf("the agent hears %+v, want the no", state)
			}
			_, err = home.AgentShare(ctx, f.agent, f.artifact, in)
			wantKind(t, err, kernel.KindForbidden, "asking again after the no")
		})
	}
}

// Where the key didn't change, Undo works as before.
func TestUndoWithTheSameHostKeyOpensTheRequest(t *testing.T) {
	f, home, _, host := twoServers(t)
	id := f.asked(t, home, host.ID, sharing.AgentShareInput{To: "Team"})
	_, err := home.DecidePublish(ctx, f.ana, id, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny})
	must(t, err)
	must(t, home.UndoPublishDecision(ctx, f.ana, id))
	out, err := home.DecidePublish(ctx, f.ana, id, allowFirst)
	must(t, err)
	if out.Status != sharingdomain.SharePublished {
		t.Fatalf("allowed after undo: %+v", out)
	}
}

// claim leaves the request as an allow does that the server stopped in.
func (f *fixture) claim(t *testing.T, id string) {
	t.Helper()
	if ok, err := f.Store.Sharing().ClaimPublishRequest(ctx, f.ana, id, f.Clock.Now(), 1); err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}
}

// An allow the server stopped in, before anything went out, closes when the
// key changes, and the agent hears it.
func TestAnotherHostKeyClosesAnInterruptedAllow(t *testing.T) {
	for name, in := range placesOnTeam {
		t.Run(name, func(t *testing.T) {
			f, home, w, host := twoServers(t)
			id := f.asked(t, home, host.ID, in)
			f.claim(t, id)
			f.anotherKey(t, home, host.ID)
			nothingWaits(t, f, home)
			_, err := home.PublishRequestState(ctx, f.agent, id)
			wantKind(t, err, kernel.KindNotFound, "the request that closed")
			_, err = f.homeAt(w, f.Clock).DecidePublish(ctx, f.ana, id, allowFirst)
			wantKind(t, err, kernel.KindConflict, "the yes tried again")
			if len(w.sentIDs) != 0 {
				t.Fatal("it went out over the connection that took the place")
			}
		})
	}
}

// One whose copy was made already is allowed: the copy is there.
func TestAnotherHostKeyFinishesAnAllowWhoseCopyIsThere(t *testing.T) {
	f, home, w, host := twoServers(t)
	id := f.asked(t, home, host.ID, sharing.AgentShareInput{To: "Team"})
	f.claim(t, id)
	sent := sharingdomain.NewSent(sharingdomain.Original{Owner: f.ana, ArtifactID: f.artifact, Title: "Plan", Version: 1},
		sharingdomain.AudiencePublic, false, f.Clock.Now())
	sent.ID, sent.HostID, sent.RemoteID, sent.Link = kernel.DerivedID("sc", id), host.ID, "c_1", teamURL+"/p/plan"
	must(t, f.Store.Sharing().CreateSent(ctx, sent))
	f.anotherKey(t, home, host.ID)
	nothingWaits(t, f, home)
	state, err := home.PublishRequestState(ctx, f.agent, id)
	must(t, err)
	if state.Status != sharingdomain.SharePublished || state.Link != sent.Link {
		t.Fatalf("the agent hears %+v, want the link", state)
	}
	if len(w.sentIDs) != 0 {
		t.Fatal("a second copy went out")
	}
}

// The server stops after the key changed under an allow that was on its way:
// what is left closes at the next try, though nothing in memory knows why.
func TestAnAllowLeftOnAReplacedHostClosesWhenTriedAgain(t *testing.T) {
	f, home, w, host := twoServers(t)
	id := f.asked(t, home, host.ID, sharing.AgentShareInput{To: "Team"})
	f.anotherKey(t, home, host.ID)
	st := f.Store.Sharing()
	left := kernel.NewID("pr")
	req, err := st.GetPublishRequest(ctx, f.ana, id)
	must(t, err)
	req.ID, req.HostID, req.Status = left, host.ID, sharingdomain.RequestOpen
	must(t, st.CreatePublishRequest(ctx, req))
	f.claim(t, left)
	_, err = f.homeAt(w, f.Clock).DecidePublish(ctx, f.ana, left, allowFirst)
	wantKind(t, err, kernel.KindNotFound, "an allow for a connection that is gone")
	nothingWaits(t, f, home)
	if len(w.sentIDs) != 0 {
		t.Fatal("it went out")
	}
}

// storeBefore runs before once, right before the next transaction.
type storeBefore struct {
	sharing.Store
	before func()
}

func (s *storeBefore) InTx(ctx context.Context, fn func(sharing.Repo) error) error {
	if run := s.before; run != nil {
		s.before = nil
		run()
	}
	return s.Store.InTx(ctx, fn)
}

// An agent that asks in the instant the key changes leaves no request for the
// connection before, and asks again for the new one.
func TestAskingWhileTheHostKeyChangesLeavesNothing(t *testing.T) {
	for name, in := range placesOnTeam {
		t.Run(name, func(t *testing.T) {
			f, home, w, host := twoServers(t)
			_, err := home.SetHost(ctx, f.ana, host.ID, sharing.ShareHostSettings{AgentsMayPublish: new(false)})
			must(t, err)
			st := &storeBefore{Store: f.Store.Sharing()}
			asking := testService(f, st, w)
			st.before = func() { f.anotherKey(t, home, host.ID) }
			_, err = asking.AgentShare(ctx, f.agent, f.artifact, in)
			wantKind(t, err, kernel.KindConflict, "asking while the key changes")
			nothingWaits(t, f, home)
			again, err := asking.AgentShare(ctx, f.agent, f.artifact, in)
			must(t, err)
			if again.Status != sharingdomain.ShareWaiting {
				t.Fatalf("asked again: %+v", again)
			}
		})
	}
}
