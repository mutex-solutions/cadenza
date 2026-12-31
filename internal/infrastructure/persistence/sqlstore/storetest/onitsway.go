package storetest

// Changes that are on their way, past the sign-in, when their account or their
// agent session ends: nothing of them is stored after the end.

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Meet runs end while a change waits right before its transaction, and returns
// what gives end's error once the change is done. EndFirst is the simplest one.
type Meet func(t *testing.T, s Store, end func() error) (ended func() error)

// EndFirst lets the end commit before the change goes on.
func EndFirst(_ *testing.T, _ Store, end func() error) func() error {
	err := end()
	return func() error { return err }
}

// onItsWay runs then once, before the first transaction begins.
type onItsWay struct {
	library.Store
	then func()
}

func (o *onItsWay) InTx(c context.Context, fn func(library.Repo) error) error {
	if then := o.then; then != nil {
		o.then = nil
		then()
	}
	return o.Store.InTx(c, fn)
}

type sharingOnItsWay struct {
	sharing.Store
	then func()
}

func (o *sharingOnItsWay) InTx(c context.Context, fn func(sharing.Repo) error) error {
	if then := o.then; then != nil {
		o.then = nil
		then()
	}
	return o.Store.InTx(c, fn)
}

// lateWrite is a change of the account that adds something of its own.
// prepare makes what it needs.
type lateWrite struct {
	name    string
	prepare func(t *testing.T, w *sentWorld) string
	act     func(w *sentWorld, id string) error
	// kept: a suspended account still finishes it, as it adds to what is there.
	kept bool
}

func beginNote(t *testing.T, w *sentWorld) string {
	t.Helper()
	d, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Notes", Body: "one"})
	must(t, err)
	return d.ID
}

func noID(*testing.T, *sentWorld) string { return "" }

var lateWrites = []lateWrite{
	{name: "a new note", prepare: noID, act: func(w *sentWorld, _ string) error {
		_, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Late", Body: "x"})
		return err
	}},
	{name: "a note saved again", prepare: beginNote, act: func(w *sentWorld, id string) error {
		_, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{ID: id, Title: "Late", Body: "x", Revision: new(int64(1))})
		return err
	}, kept: true},
	{name: "a published note", prepare: beginNote, act: func(w *sentWorld, id string) error {
		_, err := w.lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: id})
		return err
	}},
	{name: "an upload", prepare: func(t *testing.T, w *sentWorld) string {
		w.pic = w.uploaded(t, "late")
		return ""
	}, act: func(w *sentWorld, _ string) error {
		_, err := w.lib.Upload(ctx, owner, library.UploadArtifactInput{Title: "Late", Files: []media.FileRef{w.pic}})
		return err
	}},
	{name: "an undone delete", prepare: func(t *testing.T, w *sentWorld) string {
		id := ownerCanvas(t, w.s, "Deleted").ID
		must(t, w.lib.Delete(ctx, owner, id))
		return id
	}, act: func(w *sentWorld, id string) error { return w.lib.Restore(ctx, owner, id) }, kept: true},
}

// accountEnds are what ends an account, and the refusals that say so.
var accountEnds = map[string]struct {
	end     func(Store) error
	refused []kernel.Kind
}{
	"deleted": {func(s Store) error {
		_, err := s.Archive().DeleteAccount(ctx, deletion)
		return err
	}, []kernel.Kind{kernel.KindUnauthorized, kernel.KindNotFound}},
	"suspended": {func(s Store) error {
		return s.Account().InTx(ctx, func(r account.Repo) error {
			if err := r.LockOwner(ctx, owner); err != nil {
				return err
			}
			_, err := r.SetSuspended(ctx, owner, &t0)
			return err
		})
	}, []kernel.Kind{kernel.KindForbidden}},
}

// ownRows is how many rows the account has in the tables an export carries.
func ownRows(t *testing.T, s Store) (n int) {
	t.Helper()
	for _, rows := range export(t, s, owner) {
		n += len(rows)
	}
	return n
}

func refusedAs(err error, kinds []kernel.Kind) bool {
	for _, k := range kinds {
		if kernel.Is(err, k) {
			return true
		}
	}
	return false
}

// WritesOfAnEndedAccount checks that what an account was storing when it was
// deleted or suspended is refused, and leaves nothing.
func WritesOfAnEndedAccount(t *testing.T, open func(t *testing.T) Store, meet Meet) {
	for how, e := range accountEnds {
		for _, c := range lateWrites {
			t.Run(how+"/"+c.name, func(t *testing.T) {
				s := open(t)
				w := &sentWorld{fileWorld: newFileWorld(s)}
				held := &onItsWay{Store: s.Library()}
				w.lib = w.libraryOn(held)
				id := c.prepare(t, w)
				before := 0
				var ended func() error
				held.then = func() {
					before = ownRows(t, s)
					ended = meet(t, s, func() error { return e.end(s) })
				}
				err := c.act(w, id)
				if ended == nil {
					t.Fatalf("it never reached its transaction: %v", err)
				}
				must(t, ended())
				if how == "suspended" && c.kept {
					must(t, err)
					return
				}
				if !refusedAs(err, e.refused) {
					t.Errorf("the change: %v; want it refused", err)
				}
				if how == "deleted" {
					before = 0
				}
				if after := ownRows(t, s); after != before {
					t.Errorf("the account has %d rows after its end, want %d", after, before)
				}
			})
		}
		t.Run(how+"/a received copy", func(t *testing.T) { lateCopy(t, open(t), meet, e.end, e.refused) })
		t.Run(how+"/a template", func(t *testing.T) {
			s := open(t)
			haveAccount(s, owner)
			must(t, e.end(s))
			err := s.Catalog().Change(ctx, owner, func(w catalogdomain.Writer) error {
				return w.CreateBlock(ctx, &catalogdomain.Stored{Owner: owner, Name: "late", Version: 1, Source: "x", Definition: []byte("{}"), CreatedAt: t0})
			})
			if !refusedAs(err, e.refused) || ownRows(t, s) != 0 {
				t.Errorf("the change: %v, %d rows; want it refused", err, ownRows(t, s))
			}
		})
	}
}

func (w *fileWorld) libraryOn(s library.Store) *library.Service {
	return library.NewService(library.Deps{Store: s, Files: w.files, Renderer: plainText{}, Clock: w.clock, Publisher: eventlog.NewBus(0)})
}

// lateCopy is a copy another server sends with the account's key.
func lateCopy(t *testing.T, s Store, meet Meet, end func(Store) error, refused []kernel.Kind) {
	w := &sentWorld{fileWorld: newFileWorld(s)}
	must(t, s.Sharing().SaveProfile(ctx, sharingdomain.Profile{Owner: peer, Handle: "peer", WhoCanSend: sharingdomain.SendersApprove}))
	var ended func() error
	held := &sharingOnItsWay{Store: s.Sharing(), then: func() { ended = meet(t, s, func() error { return end(s) }) }}
	_, err := w.sharing(held).Receive(ctx, &sharingdomain.HostKey{ID: "hk_1", Owner: owner}, sharing.IncomingCopy{
		Audience: sharingdomain.AudiencePerson, To: "@peer", Content: sharing.CopyContent{Title: "Plan", Kind: "post", Version: 1}})
	if ended == nil {
		t.Fatalf("it never reached its transaction: %v", err)
	}
	must(t, ended())
	if !refusedAs(err, refused) {
		t.Errorf("the copy: %v; want it refused", err)
	}
	if got, err := s.Sharing().ReceivedCopies(ctx, peer, owner); err != nil || len(got) != 0 {
		t.Errorf("%d copies arrived, %v", len(got), err)
	}
}

// sessionEnds are what ends an agent's session.
var sessionEnds = map[string]func(Store, agentWork) error{
	"revoked": func(s Store, w agentWork) error {
		return newRaceServices(s).access.RevokeSession(ctx, owner, w.a.SessionID)
	},
	"machine removed": func(s Store, w agentWork) error {
		return newRaceServices(s).access.RemoveMachine(ctx, owner, w.a.MachineID)
	},
	"account deleted": func(s Store, _ agentWork) error { return accountEnds["deleted"].end(s) },
}

// PostsOfAnEndedSession checks that what an agent was posting when its session
// was revoked, its machine removed or its account deleted is refused, and
// leaves nothing.
func PostsOfAnEndedSession(t *testing.T, open func(t *testing.T) Store, meet Meet) {
	posts := map[string]func(agentWork) library.ShowInput{
		"a new artifact": func(agentWork) library.ShowInput { return library.ShowInput{NewThread: true} },
		"a version":      func(w agentWork) library.ShowInput { return library.ShowInput{ThreadID: w.thread} },
		"a version with a question": func(w agentWork) library.ShowInput {
			return library.ShowInput{ThreadID: w.thread, Questions: []library.PostQuestion{{Text: "Which?"}}}
		},
	}
	for how, end := range sessionEnds {
		for what, input := range posts {
			t.Run(how+"/"+what, func(t *testing.T) {
				s := open(t)
				haveAccount(s, owner)
				w := newAgentWork(t, s, "Plan", false)
				var ended func() error
				held := &onItsWay{Store: s.Library(), then: func() { ended = meet(t, s, func() error { return end(s, w) }) }}
				in := input(w)
				in.Title, in.RetryID, in.Attachments, in.BaseVersion = "Late", "late", noteData("late"), 0
				out, err := libraryWith(held, newRaceServices(s)).Show(ctx, w.a, in)
				if ended == nil {
					t.Fatalf("it never reached its transaction: %v", err)
				}
				must(t, ended())
				if !refusedAs(err, []kernel.Kind{kernel.KindUnauthorized}) {
					t.Errorf("the post: %+v, %v; want it refused", out, err)
				}
				_, err = s.Library().GetPostByRetry(ctx, owner, w.a.SessionID, "late")
				wantNotFound(t, err)
			})
		}
	}
}
