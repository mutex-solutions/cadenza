package sharing_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func (f *fixture) wantDecision(t *testing.T, id, want string) {
	t.Helper()
	req, err := f.Store.Sharing().GetPublishRequest(ctx, f.ana, id)
	must(t, err)
	if req.Status != want {
		t.Fatalf("decision %s, want %s", req.Status, want)
	}
}

func TestAllowCancelledDuringUpload(t *testing.T) {
	for name, in := range placesOnTeam {
		t.Run(name, func(t *testing.T) {
			f, home, w, h := twoServers(t)
			id := f.asked(t, home, h.ID, in)
			call, cancel := context.WithCancel(ctx)
			defer cancel()
			w.beforeAnswer = func() {
				f.anotherKey(t, home, h.ID)
				state, err := home.PublishRequestState(ctx, f.agent, id)
				must(t, err)
				if state.Status != sharingdomain.ShareWaiting {
					t.Fatal("active claim closed")
				}
				cancel()
			}
			if _, err := home.DecidePublish(call, f.ana, id, allowFirst); err == nil {
				t.Fatal("upload succeeded")
			}
			f.wantDecision(t, id, sharingdomain.RequestExpired)
			if len(w.sentIDs) != 0 {
				t.Fatal("copy went out")
			}
		})
	}
}

type cancelOnReply struct {
	*across
	cancel context.CancelFunc
}

func (w cancelOnReply) Create(ctx context.Context, c sharing.Conn, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	out, err := w.across.Create(ctx, c, in)
	w.cancel()
	return out, err
}

func TestAllowCancelledAfterReply(t *testing.T) {
	for name, in := range placesOnTeam {
		for _, source := range []string{"current", "old"} {
			t.Run(name+"/"+source, func(t *testing.T) {
				f, _, w, h := twoServers(t)
				w.old = source == "old"
				call, cancel := context.WithCancel(ctx)
				defer cancel()
				home := testService(f, f.Store.Sharing(), cancelOnReply{w, cancel})
				id := f.asked(t, home, h.ID, in)
				_, err := home.DecidePublish(call, f.ana, id, allowFirst)
				must(t, err)
				f.wantDecision(t, id, sharingdomain.RequestAllowed)
				if len(w.sentIDs) != 1 {
					t.Fatalf("sent %d times", len(w.sentIDs))
				}
			})
		}
	}
}

type refusedReply struct {
	sharing.Store
	bounded bool
}

func (s *refusedReply) DropUnfinishedSent(ctx context.Context, owner kernel.OwnerID, id string) error {
	_, s.bounded = ctx.Deadline()
	return s.Store.DropUnfinishedSent(ctx, owner, id)
}

func TestAllowCancelledAfterRefusalBoundsCleanup(t *testing.T) {
	f, _, w, h := twoServers(t)
	call, cancel := context.WithCancel(ctx)
	defer cancel()
	st := &refusedReply{Store: f.Store.Sharing()}
	home := testService(f, st, cancelOnReply{w, cancel})
	id := f.asked(t, home, h.ID, sharing.AgentShareInput{To: "Team"})
	w.deny = kernel.Forbidden("the source says no")
	_, err := home.DecidePublish(call, f.ana, id, allowFirst)
	wantKind(t, err, kernel.KindForbidden, "source refused")
	if !st.bounded {
		t.Fatal("cleanup had no deadline")
	}
	f.wantDecision(t, id, sharingdomain.RequestOpen)
}

func TestReadingAnInterruptedAllow(t *testing.T) {
	for _, when := range []string{"before upload", "after reply", "source gone"} {
		t.Run(when, func(t *testing.T) {
			f, home, w, h := twoServers(t)
			id := f.asked(t, home, h.ID, sharing.AgentShareInput{To: "Team"})
			switch when {
			case "after reply":
				broken := testService(f, &finishCrashStore{Store: f.Store.Sharing(), fail: true}, w)
				if _, err := broken.DecidePublish(ctx, f.ana, id, allowFirst); err == nil {
					t.Fatal("expected interrupted decision")
				}
			case "source gone":
				f.anotherKey(t, home, h.ID)
				st := f.Store.Sharing()
				req, err := st.GetPublishRequest(ctx, f.ana, id)
				must(t, err)
				id = kernel.NewID("pr")
				req.ID, req.Status = id, sharingdomain.RequestOpen
				must(t, st.CreatePublishRequest(ctx, req))
				f.claim(t, id)
			default:
				f.claim(t, id)
			}
			restarted := f.homeAt(w, f.Clock)
			switch when {
			case "after reply":
				state, err := restarted.PublishRequestState(ctx, f.agent, id)
				must(t, err)
				if state.Status != sharingdomain.SharePublished || len(w.sentIDs) != 1 {
					t.Fatalf("state %s after %d sends", state.Status, len(w.sentIDs))
				}
			case "source gone":
				nothingWaits(t, f, restarted)
			default:
				_, err := restarted.PublishRequests(ctx, f.ana)
				must(t, err)
				f.wantDecision(t, id, sharingdomain.RequestOpen)
			}
			if when != "after reply" && w.uploads != 0 {
				t.Fatal("read sent a copy")
			}
		})
	}
}

func TestReadingAnInterruptedAllowNeverRetriesAnUnconfirmedCopy(t *testing.T) {
	f, home, w, h := twoServers(t)
	agentsAsk(t, f, home, h)
	id := lostAllow(t, f, home, w, sharing.AgentShareInput{To: h.Name})
	f.claim(t, id)
	restarted := f.homeAt(w, f.Clock)
	state, err := restarted.PublishRequestState(ctx, f.agent, id)
	must(t, err)
	if state.Status != sharingdomain.ShareWaiting || len(w.sentIDs) != 1 {
		t.Fatalf("state %s after %d attempts", state.Status, len(w.sentIDs))
	}
	f.wantDecision(t, id, sharingdomain.RequestOpen)
}

// goneAfterCopy is a store whose caller goes away right after a copy was recorded.
type goneAfterCopy struct {
	sharing.Store
	cancel context.CancelFunc
}

type goneAfterCopyRepo struct {
	sharing.Repo
	made *bool
}

func (s goneAfterCopy) InTx(ctx context.Context, fn func(sharing.Repo) error) error {
	made := false
	err := s.Store.InTx(ctx, func(r sharing.Repo) error { return fn(goneAfterCopyRepo{r, &made}) })
	if made {
		s.cancel()
	}
	return err
}

func (r goneAfterCopyRepo) CreateSent(ctx context.Context, sent *sharingdomain.Sent) error {
	*r.made = true
	return r.Repo.CreateSent(ctx, sent)
}

// A copy that a person here has is allowed, though the caller went away
// before the answer was put together.
func TestAllowCancelledAfterTheCopyWasRecorded(t *testing.T) {
	f := setup(t)
	id := f.ask(t, f.agent, "").RequestID
	call, cancel := context.WithCancel(ctx)
	defer cancel()
	svc := testService(f, goneAfterCopy{f.Store.Sharing(), cancel}, nil)
	_, _ = svc.DecidePublish(call, f.ana, id, allowFirst) // nobody hears the answer
	f.wantDecision(t, id, sharingdomain.RequestAllowed)
	if items := f.shared(t, f.bao); len(items) != 1 {
		t.Fatalf("%d copies, want one", len(items))
	}
}

// lookedUp runs then once, after a request was looked up, and fails with err if set.
type lookedUp struct {
	sharing.Store
	then func()
	err  error
}

func (s *lookedUp) GetPublishRequest(ctx context.Context, owner kernel.OwnerID, id string) (*sharingdomain.PublishRequest, error) {
	if s.err != nil {
		return nil, s.err
	}
	req, err := s.Store.GetPublishRequest(ctx, owner, id)
	if run := s.then; run != nil {
		s.then = nil
		run()
	}
	return req, err
}

// A read that opens an interrupted request again doesn't get in the way of
// the owner's Allow at the same moment.
func TestAllowWhileAReadOpensTheRequestAgain(t *testing.T) {
	f, home, w, h := twoServers(t)
	id := f.asked(t, home, h.ID, sharing.AgentShareInput{To: "Team"})
	f.claim(t, id)
	st := &lookedUp{Store: f.Store.Sharing()}
	svc := testService(f, st, w)
	st.then = func() {
		_, err := svc.PublishRequests(ctx, f.ana)
		must(t, err)
		f.wantDecision(t, id, sharingdomain.RequestOpen)
	}
	_, err := svc.DecidePublish(ctx, f.ana, id, allowFirst)
	must(t, err)
	f.wantDecision(t, id, sharingdomain.RequestAllowed)
	if len(w.sentIDs) != 1 {
		t.Fatalf("sent %d times", len(w.sentIDs))
	}
}

// The owner still sees what waits when an interrupted request can't be
// settled just now, and the next read settles it.
func TestAnInterruptedAllowThatCannotBeSettledStillWaits(t *testing.T) {
	f, home, w, h := twoServers(t)
	id := f.asked(t, home, h.ID, sharing.AgentShareInput{To: "Team"})
	f.claim(t, id)
	st := &lookedUp{Store: f.Store.Sharing(), err: kernel.Unavailable("busy")}
	svc := testService(f, st, w)
	for _, want := range []string{sharingdomain.RequestPublishing, sharingdomain.RequestOpen} {
		list, err := svc.PublishRequests(ctx, f.ana)
		must(t, err)
		if len(list.Requests) != 1 {
			t.Fatalf("%d requests wait, want one", len(list.Requests))
		}
		f.wantDecision(t, id, want)
		st.err = nil
	}
}
