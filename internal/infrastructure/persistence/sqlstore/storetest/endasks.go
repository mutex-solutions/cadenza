package storetest

// What an agent asked the owner, against the end of who asked or of what it
// asked about: its CLI removed, or its artifact deleted. Whichever commits
// first, the owner keeps no question or request that nobody can act on, and
// neither side is told to try again because the two deadlocked.

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// askEndTests are the tests of changes that meet the end of a CLI or artifact.
func askEndTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"AskEndRaces":          testAskEndRaces,
		"AttachBothWays":       testAttachBothWays,
		"TakeBackAfterRemoval": testTakeBackAfterRemoval,
	}
}

// askWorld is the services that ask, answer and end over one store.
type askWorld struct {
	s     Store
	lib   *library.Service
	share *sharing.Service
	perms *permission.Service
	ends  *access.Service
}

// snapshots lets every agent and the owner read every artifact.
type snapshots struct{ sharing.Artifacts }

func (snapshots) CheckRead(context.Context, library.Actor, string) error { return nil }

func (snapshots) AgentSnapshot(context.Context, library.Actor, string) (library.Snapshot, error) {
	return library.Snapshot{Version: 1}, nil
}

func (snapshots) Snapshot(context.Context, kernel.OwnerID, string, int) (library.Snapshot, error) {
	return library.Snapshot{Version: 1}, nil
}

// publicServer is a server in Public mode, where people send to each other.
// Every send to an email fails once its request is claimed, after running
// during.
type publicServer struct {
	sharing.Accounts
	during func()
}

func (publicServer) Public() bool { return true }

func (p publicServer) ByEmail(context.Context, string) (*account.Account, error) {
	if p.during != nil {
		p.during()
	}
	return nil, kernel.Unavailable("no copy today")
}

func newAskWorld(t *testing.T, s Store) askWorld {
	t.Helper()
	p := sharingdomain.DefaultProfile(owner)
	p.Handle = "ana"
	must(t, s.Sharing().SaveProfile(ctx, p))
	svc := newRaceServices(s)
	return askWorld{s: s, lib: libraryWith(s.Library(), svc), perms: svc.perms, ends: svc.access, share: shareWith(s, publicServer{})}
}

func shareWith(s Store, a publicServer) *sharing.Service {
	return sharing.NewService(sharing.Deps{Store: s.Sharing(), Artifacts: snapshots{}, Accounts: a,
		Clock: kernel.NewFakeClock(t0), Publisher: eventlog.NewBus(0)})
}

// libraryWith is a library that also decides what other agents may read.
func libraryWith(store library.Store, svc raceServices) *library.Service {
	return library.NewService(library.Deps{Store: store, Files: storedFiles{}, Renderer: plainText{}, Templates: anyTemplate{},
		Permissions: svc.perms, Sessions: svc.access, Clock: kernel.NewFakeClock(t0), Publisher: eventlog.NewBus(0)})
}

// ask is one change to what an agent asked. prepare returns the id act
// changes; refused are the kinds of error act may end with when the end came
// first (or, for an allow, because its copy failed).
type ask struct {
	name    string
	prepare func(t *testing.T, x askWorld, w agentWork) []string
	act     func(x askWorld, w agentWork, ids []string) error
	refused []kernel.Kind
}

func nothing(*testing.T, askWorld, agentWork) []string { return nil }

func canvases(t *testing.T, x askWorld, _ agentWork) []string {
	t.Helper()
	return []string{ownerCanvas(t, x.s, "One").ID, ownerCanvas(t, x.s, "Two").ID}
}

func shareRequest(t *testing.T, x askWorld, w agentWork) []string {
	t.Helper()
	out, err := x.share.AgentShare(ctx, w.a, w.thread, sharing.AgentShareInput{ToPerson: "bao@example.com"})
	must(t, err)
	return []string{out.RequestID}
}

// accessRequest is an answered request of the agent to read an artifact.
func accessRequest(decision string) func(*testing.T, askWorld, agentWork) []string {
	return func(t *testing.T, x askWorld, w agentWork) []string {
		t.Helper()
		c := ownerCanvas(t, x.s, "Private")
		v := permissiondomain.Viewer{Owner: owner, MachineID: w.a.MachineID, SessionID: w.a.SessionID}
		_, err := x.perms.Request(ctx, v, permissiondomain.Artifact{ID: c.ID, Owner: owner, Author: permissiondomain.AuthorOwner}, "", false)
		must(t, err)
		open, err := x.s.Permission().ListOpenRequests(ctx, owner, t0)
		must(t, err)
		for _, r := range open {
			if r.ArtifactID == c.ID {
				must(t, x.perms.DecideRequest(ctx, owner, r.ID, decision))
				return []string{r.ID}
			}
		}
		t.Fatal("the request isn't waiting")
		return nil
	}
}

func undoAccess(x askWorld, _ agentWork, ids []string) error {
	return x.perms.UndoDecision(ctx, owner, ids[0])
}

// asks are every change that opens, closes or reopens something an agent asked.
func asks() []ask {
	gone := []kernel.Kind{kernel.KindUnauthorized, kernel.KindNotFound}
	closed := []kernel.Kind{kernel.KindConflict, kernel.KindNotFound}
	askWith := func(in library.AskInput) func(askWorld, agentWork, []string) error {
		return func(x askWorld, w agentWork, _ []string) error {
			in := in
			if !in.NewThread && in.Why == "" {
				in.PostID = w.post
			}
			if in.Replaces != "" {
				in.Replaces = w.open
			}
			_, err := x.lib.Ask(ctx, w.a, in)
			return err
		}
	}
	return []ask{
		{"answer", nothing, func(x askWorld, w agentWork, _ []string) error {
			_, err := x.lib.Answer(ctx, owner, w.open, library.AnswerInput{Text: "yes"})
			return err
		}, closed},
		{"answer with artifacts", canvases, func(x askWorld, w agentWork, ids []string) error {
			_, err := x.lib.Answer(ctx, owner, w.open, library.AnswerInput{Text: "use these", Artifacts: ids})
			return err
		}, closed},
		{"reply with artifacts", canvases, func(x askWorld, w agentWork, ids []string) error {
			_, err := x.lib.AddReply(ctx, owner, library.ReplyInput{PostID: w.post, Kind: librarydomain.ReplyNote, Text: "use these", Artifacts: ids})
			return err
		}, closed},
		{"dismiss", nothing, func(x askWorld, w agentWork, _ []string) error { return x.lib.Dismiss(ctx, owner, w.open) }, closed},
		{"take back", func(t *testing.T, x askWorld, w agentWork) []string {
			t.Helper()
			out, err := x.lib.Answer(ctx, owner, w.open, library.AnswerInput{Text: "yes"})
			must(t, err)
			return []string{out.ReplyID}
		}, func(x askWorld, _ agentWork, ids []string) error { return x.lib.TakeBack(ctx, owner, ids[0]) }, []kernel.Kind{kernel.KindNotFound}},
		{"ask", nothing, askWith(library.AskInput{Text: "next?", RetryID: "next"}), gone},
		{"ask in a new artifact", nothing, askWith(library.AskInput{Text: "next?", NewThread: true, RetryID: "next"}), gone},
		{"ask instead", nothing, askWith(library.AskInput{Text: "next?", Replaces: "open", RetryID: "next"}),
			append([]kernel.Kind{kernel.KindConflict}, gone...)},
		{"ask with reasons in a new artifact", nothing, askWith(library.AskInput{Text: "next?", NewThread: true, Why: "news", IfYes: "go", IfNo: "stop",
			RetryID: "next"}), gone},
		{"ask instead, with reasons", nothing, askWith(library.AskInput{Text: "next?", Replaces: "open", Why: "news", IfYes: "go", IfNo: "stop",
			RetryID: "next"}), append([]kernel.Kind{kernel.KindConflict}, gone...)},
		{"share", nothing, func(x askWorld, w agentWork, _ []string) error {
			_, err := x.share.AgentShare(ctx, w.a, w.thread, sharing.AgentShareInput{ToPerson: "bao@example.com"})
			return err
		}, gone},
		{"undo a denied share", func(t *testing.T, x askWorld, w agentWork) []string {
			t.Helper()
			ids := shareRequest(t, x, w)
			_, err := x.share.DecidePublish(ctx, owner, ids[0], sharing.PublishAnswer{Decision: sharingdomain.PublishDeny, Version: 0})
			must(t, err)
			return ids
		}, func(x askWorld, _ agentWork, ids []string) error {
			return x.share.UndoPublishDecision(ctx, owner, ids[0])
		}, closed},
		{"allow a share that fails", shareRequest, func(x askWorld, _ agentWork, ids []string) error {
			_, err := x.share.DecidePublish(ctx, owner, ids[0], sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
			return err
		}, []kernel.Kind{kernel.KindUnavailable, kernel.KindConflict}},
		{"undo a denied read", accessRequest(permissiondomain.DecisionDeny), undoAccess, closed},
		{"undo an allowed read", accessRequest(permissiondomain.DecisionAllow), undoAccess, closed},
	}
}

// deadlocked reports whether the database ended err's transaction to let
// another one go on.
func deadlocked(err error) bool {
	var pg interface{ SQLState() string }
	return errors.As(err, &pg)
}

// checkAct fails on any error of act but those the end explains.
func checkAct(t *testing.T, c ask, err error) {
	t.Helper()
	if deadlocked(err) {
		t.Fatalf("%s: %v", c.name, err)
	}
	if _, err := refusedBy(err, c.refused...); err != nil {
		t.Fatalf("%s: %v", c.name, err)
	}
}

// wantNothingAsked fails if anything still waits for the owner that the ended
// agents asked, or a removed CLI can still read something.
func wantNothingAsked(t *testing.T, x askWorld, removed bool, works ...agentWork) {
	t.Helper()
	shares, err := x.s.Sharing().ListOpenPublishRequests(ctx, owner)
	must(t, err)
	reads, err := x.s.Permission().ListOpenRequests(ctx, owner, t0)
	must(t, err)
	for _, w := range works {
		for _, r := range shares {
			if r.MachineID == w.a.MachineID {
				t.Errorf("a share request is left: %+v", r)
			}
		}
		if !removed {
			continue
		}
		for _, r := range reads {
			if r.MachineID == w.a.MachineID {
				t.Errorf("a request to read is left: %+v", r)
			}
		}
		ths, err := x.s.Library().Continuable(ctx, permissiondomain.Viewer{Owner: owner, MachineID: w.a.MachineID, SessionID: w.a.SessionID}, 10)
		must(t, err)
		for _, th := range ths {
			wantOpenQuestions(t, x.s, agentWork{thread: th.ID}, 0)
		}
		gs, err := x.s.Permission().ListGrants(ctx, owner, "")
		must(t, err)
		for _, g := range gs {
			if g.SubjectID == w.a.MachineID || g.SubjectID == w.a.SessionID {
				t.Errorf("a grant is left: %+v", g)
			}
		}
	}
}

// askPairs keeps the many cases below short; LockOrder covers each order for sure.
const askPairs = 8

// Every change to what an agent asked, at the same moment as its CLI is
// removed, and as its artifact is deleted.
func testAskEndRaces(t *testing.T, s Store) {
	x := newAskWorld(t, s)
	for _, removed := range []bool{true, false} {
		for _, c := range asks() {
			t.Run(fmt.Sprintf("%s, removed %v", c.name, removed), func(t *testing.T) {
				works, ids := make([]agentWork, askPairs), make([][]string, askPairs)
				for p := range works {
					works[p] = newAgentWork(t, s, "Plan", false)
					ids[p] = c.prepare(t, x, works[p])
				}
				acted, ended := make([]error, askPairs), make([]error, askPairs)
				raceSidesOf(askPairs, func(p int) { acted[p] = c.act(x, works[p], ids[p]) },
					func(p int) { ended[p] = x.end(works[p], removed) })
				mustAll(t, ended)
				for i, err := range acted {
					act := c
					// Delete can win between checking the version and locking the artifact for the send.
					// A missing artifact is never expected when only the CLI was removed.
					if !removed && c.name == "allow a share that fails" && kernel.Is(err, kernel.KindNotFound) {
						_, gone := s.Library().GetThread(ctx, owner, works[i].thread)
						wantNotFound(t, gone)
						act.refused = []kernel.Kind{kernel.KindNotFound}
					}
					checkAct(t, act, err)
				}
				wantNothingAsked(t, x, removed, works...)
			})
		}
	}
}

func (x askWorld) end(w agentWork, removed bool) error {
	if removed {
		return x.ends.RemoveMachine(ctx, owner, w.a.MachineID)
	}
	return x.lib.Delete(ctx, owner, w.thread)
}

// Replies that attach the same artifacts in opposite orders.
func testAttachBothWays(t *testing.T, s Store) {
	x := newAskWorld(t, s)
	works := make([]agentWork, racePairs)
	for p := range works {
		works[p] = newAgentWork(t, s, "Plan", false)
	}
	both := canvases(t, x, works[0])
	reply := func(errs []error, order []string) func(p int) {
		return func(p int) {
			_, errs[p] = x.lib.AddReply(ctx, owner, library.ReplyInput{PostID: works[p].post, Kind: librarydomain.ReplyNote, Text: "use these", Artifacts: order})
		}
	}
	there, back := make([]error, racePairs), make([]error, racePairs)
	raceSides(reply(there, both), reply(back, []string{both[1], both[0]}))
	mustAll(t, there, back)
}

// A question answered before its CLI was removed doesn't come back when the
// answer is taken back; with the CLI there, it does.
func testTakeBackAfterRemoval(t *testing.T, s Store) {
	x := newAskWorld(t, s)
	for _, removed := range []bool{false, true} {
		w := newAgentWork(t, s, "Plan", false)
		out, err := x.lib.Answer(ctx, owner, w.open, library.AnswerInput{Text: "yes"})
		must(t, err)
		want, left := librarydomain.QuestionOpen, 1
		if removed {
			must(t, x.end(w, true))
			want, left = librarydomain.QuestionDismissed, 0
		}
		must(t, x.lib.TakeBack(ctx, owner, out.ReplyID))
		q, err := s.Library().GetQuestion(ctx, owner, w.open)
		must(t, err)
		if q.Status != want {
			t.Fatalf("removed %v: the question is %s, want %s", removed, q.Status, want)
		}
		wantOpenQuestions(t, s, w, left)
	}
}

// LockOrder puts one side of each race exactly inside the other, on an
// engine that runs transactions side by side: wait returns once a transaction
// waits for a lock.
func LockOrder(t *testing.T, s Store, wait func()) {
	x := newAskWorld(t, s)
	for _, c := range asks() {
		t.Run(c.name+", then removed", func(t *testing.T) { endInsideAct(t, x, c, wait) })
		t.Run("removed, then "+c.name, func(t *testing.T) { actInsideEnd(t, x, c, wait) })
	}
	t.Run("a share fails as its CLI is removed", func(t *testing.T) { failInsideEnd(t, x, wait) })
}

// endInsideAct removes the CLI when act holds the lock of its first artifact.
func endInsideAct(t *testing.T, x askWorld, c ask, wait func()) {
	w := newAgentWork(t, x.s, "Plan", false)
	ids := c.prepare(t, x, w)
	ended, started := make(chan error, 1), false
	paused := x
	paused.lib = libraryWith(&heldThread{Store: x.s.Library(), then: func() {
		started = true
		go func() { ended <- x.end(w, true) }()
		wait()
	}}, raceServices{access: x.ends, perms: x.perms})
	err := c.act(paused, w, ids)
	if !started { // not a library change: it holds no artifact here
		ended <- x.end(w, true)
	}
	must(t, <-ended)
	checkAct(t, c, err)
	if started && err != nil {
		t.Fatalf("came first, but was refused: %v", err)
	}
	wantNothingAsked(t, x, true, w)
}

// actInsideEnd runs act when the removal is about to commit: act must wait
// and then see the CLI gone.
func actInsideEnd(t *testing.T, x askWorld, c ask, wait func()) {
	w := newAgentWork(t, x.s, "Plan", false)
	ids := c.prepare(t, x, w)
	acted := make(chan error, 1)
	ends := access.NewService(&beforeCommit{Store: x.s.Access(), then: func() {
		go func() { acted <- c.act(x, w, ids) }()
		wait()
	}}, kernel.NewFakeClock(t0), eventlog.NewBus(0))
	must(t, ends.RemoveMachine(ctx, owner, w.a.MachineID))
	checkAct(t, c, <-acted)
	wantNothingAsked(t, x, true, w)
}

// failInsideEnd lets the copy of an allowed share fail when the removal is
// about to commit: the request must not open again.
func failInsideEnd(t *testing.T, x askWorld, wait func()) {
	w := newAgentWork(t, x.s, "Plan", false)
	ids := shareRequest(t, x, w)
	removing, ended := make(chan struct{}), make(chan error, 1)
	ends := access.NewService(&beforeCommit{Store: x.s.Access(), then: func() {
		close(removing)
		wait()
	}}, kernel.NewFakeClock(t0), eventlog.NewBus(0))
	share := shareWith(x.s, publicServer{during: func() {
		go func() { ended <- ends.RemoveMachine(ctx, owner, w.a.MachineID) }()
		<-removing
	}})
	_, err := share.DecidePublish(ctx, owner, ids[0], sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
	must(t, <-ended)
	if !kernel.Is(err, kernel.KindUnavailable) || deadlocked(err) {
		t.Fatalf("the allow: %v", err)
	}
	wantNothingAsked(t, x, true, w)
}

// heldThread runs then once, when a transaction first holds an artifact.
type heldThread struct {
	library.Store
	then func()
}

func (h *heldThread) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return h.Store.InTx(ctx, func(r library.Repo) error { return fn(heldThreadRepo{r, h}) })
}

type heldThreadRepo struct {
	library.Repo
	h *heldThread
}

func (r heldThreadRepo) GetThreadForUpdate(ctx context.Context, o kernel.OwnerID, id string) (*library.Thread, error) {
	t, err := r.Repo.GetThreadForUpdate(ctx, o, id)
	if then := r.h.then; then != nil && err == nil {
		r.h.then = nil
		then()
	}
	return t, err
}

// beforeCommit runs then once, after a transaction of access changed all it
// changes.
type beforeCommit struct {
	access.Store
	then func()
}

func (b *beforeCommit) InTx(ctx context.Context, fn func(access.Repo) error) error {
	return b.Store.InTx(ctx, func(r access.Repo) error {
		if err := fn(r); err != nil {
			return err
		}
		b.then()
		return nil
	})
}
