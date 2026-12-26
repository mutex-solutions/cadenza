package sharing_test

// What a request may still lead to when asks, answers and copies cross each
// other: one copy per person, no answer missed, no request left behind.

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// askMode shares the artifact with Bao, once or kept up to date.
func (f *fixture) askMode(sync bool) (sharing.AgentShareOutput, error) {
	return f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao", Sync: sync})
}

func (f *fixture) deny(t *testing.T, id string) {
	t.Helper()
	_, err := f.Sharing.DecidePublish(ctx, f.ana, id, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny, Version: 0})
	must(t, err)
}

func (f *fixture) status(t *testing.T, id string) string {
	t.Helper()
	req, err := f.Store.Sharing().GetPublishRequest(ctx, f.ana, id)
	must(t, err)
	return req.Status
}

// beforeTx runs hook once, just before the service's next transaction: what
// another device or agent does in that moment.
type beforeTx struct {
	sharing.Store
	hook func()
}

func (s *beforeTx) InTx(ctx context.Context, fn func(sharing.Repo) error) error {
	if hook := s.hook; hook != nil {
		s.hook = nil
		hook()
	}
	return s.Store.InTx(ctx, fn)
}

// An app that names no version shows neither the version nor whether the
// copy keeps up to date. A refusal another device got tells its owner nothing.
func TestAllowFromAnAppThatNamesNoVersion(t *testing.T) {
	t.Run("the work moved on", func(t *testing.T) {
		f := setup(t)
		out := f.ask(t, f.agent, "")
		f.publish(t, f.artifact)
		wantKind(t, f.allow(t, out.RequestID, 1), kernel.KindConflict, "another device's allow of version 1")
		for range 2 {
			wantKind(t, f.allow(t, out.RequestID, 0), kernel.KindConflict, "an allow that names no version")
		}
		if got := f.sentVersions(t); len(got) != 0 {
			t.Fatalf("sent versions %v that nobody saw", got)
		}
		must(t, f.allow(t, out.RequestID, 2))
	})
	t.Run("a copy that keeps up to date", func(t *testing.T) {
		f := setup(t)
		out, err := f.askMode(true)
		must(t, err)
		wantKind(t, f.allow(t, out.RequestID, 0), kernel.KindConflict, "an allow that doesn't know it keeps up to date")
		must(t, f.allow(t, out.RequestID, 1))
	})
}

// A no is found behind a newer request that waits, and by any spelling of the person.
func TestANoIsFoundBehindANewerRequest(t *testing.T) {
	f := setup(t)
	once := f.ask(t, f.agent, "")
	f.Clock.Advance(time.Second)
	_, err := f.askMode(true)
	must(t, err)
	f.deny(t, once.RequestID)
	f.Clock.Advance(sharingdomain.UndoWindow)
	f.publish(t, f.artifact)
	_, err = f.askMode(true)
	wantKind(t, err, kernel.KindForbidden, "asking for the new version after a no")
	_, err = f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "bao"})
	wantKind(t, err, kernel.KindForbidden, "asking for the same person without the @")
}

// A no that lands while the agent asks again is not missed: the agent waits
// on it while you can still undo it, and hears it after that.
func TestANoWhileTheAgentAsksAgain(t *testing.T) {
	f := setup(t)
	out := f.ask(t, f.agent, "")
	f.publish(t, f.artifact)
	svc := testService(f, &beforeTx{Store: f.Store.Sharing(), hook: func() { f.deny(t, out.RequestID) }}, nil)
	again, err := svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	if again.Status != sharingdomain.ShareWaiting || again.RequestID != out.RequestID {
		t.Fatalf("an ask that crossed the no: %+v, want it to wait on %s", again, out.RequestID)
	}
	f.Clock.Advance(sharingdomain.UndoWindow)
	_, err = svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	wantKind(t, err, kernel.KindForbidden, "an ask after the no can't be undone any more")
}

// A person holds one copy: allowing one of two requests closes the other
// unanswered, and asking again names the copy instead of a request that
// could never be allowed. Its owner's Keep up to date stays as it was.
func TestAllowingOneClosesTheOtherForAPerson(t *testing.T) {
	for _, sync := range []bool{false, true} {
		t.Run(fmt.Sprintf("allow the one that keeps up to date: %v", sync), func(t *testing.T) {
			f := setup(t)
			allowed, err := f.askMode(sync)
			must(t, err)
			other, err := f.askMode(!sync)
			must(t, err)
			must(t, f.allow(t, allowed.RequestID, 1))
			if got := f.status(t, other.RequestID); got != sharingdomain.RequestExpired {
				t.Fatalf("the other request is %s, want closed", got)
			}
			_, err = f.askMode(!sync)
			wantKind(t, err, kernel.KindConflict, "asking for the other kind of copy")
			out, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
			must(t, err)
			if len(out.Copies) != 1 || (out.Copies[0].Sync == sharingdomain.SyncAuto) != sync {
				t.Fatalf("copies %+v", out.Copies)
			}
		})
	}
}

// Allowing a request for someone the owner sent a copy to meanwhile can
// never work, so it closes instead of waiting for ever.
func TestAllowForSomeoneWhoHasACopyClosesTheRequest(t *testing.T) {
	f := setup(t)
	out := f.ask(t, f.agent, "")
	f.send(t, "@bao")
	wantKind(t, f.allow(t, out.RequestID, 1), kernel.KindConflict, "allowing a second copy")
	if got := f.status(t, out.RequestID); got != sharingdomain.RequestExpired {
		t.Fatalf("the request is %s, want closed", got)
	}
}

// Two allows for one person that overlap send one copy, here and through a
// share host.
func TestOverlappingAllowsSendOneCopy(t *testing.T) {
	t.Run("here", func(t *testing.T) {
		f := setup(t)
		once := f.ask(t, f.agent, "")
		synced, err := f.askMode(true)
		must(t, err)
		svc := testService(f, &beforeTx{Store: f.Store.Sharing(), hook: func() { must(t, f.allow(t, once.RequestID, 1)) }}, nil)
		_, err = svc.DecidePublish(ctx, f.ana, synced.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
		wantKind(t, err, kernel.KindConflict, "the overlapping allow")
		if got := f.sentVersions(t); len(got) != 1 {
			t.Fatalf("%d copies for one person", len(got))
		}
	})
	t.Run("through a host", func(t *testing.T) {
		f := setup(t)
		h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://host.test", Key: sharingdomain.PrefixHostKey + "k"})
		must(t, err)
		ids := []string{kernel.NewID("pr"), kernel.NewID("pr")}
		for i, id := range ids {
			must(t, f.Store.Sharing().CreatePublishRequest(ctx, &sharingdomain.PublishRequest{ID: id, Owner: f.ana,
				SessionID: f.agent.SessionID, MachineID: f.agent.MachineID, Agent: f.agent.Agent, ArtifactID: f.artifact,
				Dest: sharingdomain.DestPerson, HostID: h.ID, To: "@mai", Sync: i == 1, Version: 1,
				Status: sharingdomain.RequestOpen, CreatedAt: f.Clock.Now()}))
		}
		remote := &duringCreate{}
		svc := testService(f, f.Store.Sharing(), remote)
		var second error
		remote.hook = func() {
			_, second = svc.DecidePublish(ctx, f.ana, ids[1], sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
		}
		_, err = svc.DecidePublish(ctx, f.ana, ids[0], sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
		must(t, err)
		wantKind(t, second, kernel.KindConflict, "the overlapping allow")
		if remote.count() != 1 {
			t.Fatalf("the host got %d copies for one person", remote.count())
		}
	})
}

// duringCreate runs hook while the host takes the first copy.
type duringCreate struct {
	countingRemote
	hook func()
}

func (r *duringCreate) Create(c context.Context, conn sharing.Conn, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	if hook := r.hook; hook != nil {
		r.hook = nil
		hook()
	}
	return r.countingRemote.Create(c, conn, in)
}

// staleArtifacts gives agents the version they read before a newer one came.
type staleArtifacts struct {
	sharing.Artifacts
	saved library.Snapshot
}

func (s staleArtifacts) AgentSnapshot(context.Context, library.Actor, string) (library.Snapshot, error) {
	return s.saved, nil
}

// An ask about version 1 that arrives after one about version 2 gets the
// newer request; it doesn't close it.
func TestADelayedAskKeepsTheNewerRequest(t *testing.T) {
	f := setup(t)
	saved, err := f.Library.AgentSnapshot(ctx, f.agent, f.artifact)
	must(t, err)
	f.publish(t, f.artifact)
	newer := f.ask(t, f.agent, "")
	late, err := sharingServiceWith(f, nil, staleArtifacts{f.Library, saved}).
		AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	if late.RequestID != newer.RequestID || f.status(t, newer.RequestID) != sharingdomain.RequestOpen {
		t.Fatalf("the late ask got %+v, the newer request %s is %s", late, newer.RequestID, f.status(t, newer.RequestID))
	}
}

// claimed is an allow of version 1 that a crash left under way with no copy out.
func (f *fixture) claimed(t *testing.T) string {
	t.Helper()
	out := f.ask(t, f.agent, "")
	ok, err := f.Store.Sharing().ClaimPublishRequest(ctx, f.ana, out.RequestID, f.Clock.Now(), 1)
	if err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}
	return out.RequestID
}

// Trying an interrupted allow again closes it when its artifact is gone, and
// opens it again when the artifact can't be read just now.
func TestInterruptedAllowWithoutItsOriginal(t *testing.T) {
	f := setup(t)
	id := f.claimed(t)
	failing := sharingServiceWith(f, nil, noCopies{f.Library})
	_, err := failing.DecidePublish(ctx, f.ana, id, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
	wantKind(t, err, kernel.KindUnavailable, "an artifact that can't be read")
	if got := f.status(t, id); got != sharingdomain.RequestOpen {
		t.Fatalf("after a failed read the request is %s, want open", got)
	}
	if ok, err := f.Store.Sharing().ClaimPublishRequest(ctx, f.ana, id, f.Clock.Now(), 1); err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}
	must(t, f.Library.Delete(ctx, f.ana, f.artifact))
	wantKind(t, f.allow(t, id, 1), kernel.KindNotFound, "an artifact that is gone")
	if got := f.status(t, id); got != sharingdomain.RequestExpired {
		t.Fatalf("after its artifact went the request is %s, want closed", got)
	}
}

// Trying an interrupted allow again after the agent asked about a newer
// version leaves one request, the newer one.
func TestInterruptedAllowGivesWayToANewerRequest(t *testing.T) {
	f := setup(t)
	id := f.claimed(t)
	f.publish(t, f.artifact)
	newer := f.ask(t, f.agent, "")
	wantKind(t, f.allow(t, id, 1), kernel.KindConflict, "allowing version 1")
	if got := f.waiting(t); got.ID != newer.RequestID || got.Version != 2 {
		t.Fatalf("waiting %+v, want %s for version 2", got, newer.RequestID)
	}
}

// After the owner switched Keep up to date on a copy, asking for it as it
// was says so: the agent isn't told the copy does what it no longer does.
func TestAskAfterTheOwnerSwitchedKeepUpToDate(t *testing.T) {
	for _, sync := range []bool{true, false} {
		t.Run(fmt.Sprintf("asked to keep up to date: %v", sync), func(t *testing.T) {
			f := setup(t)
			out, err := f.askMode(sync)
			must(t, err)
			must(t, f.allow(t, out.RequestID, 1))
			copies, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
			must(t, err)
			_, err = f.Sharing.SetSync(ctx, f.ana, copies.Copies[0].ID, !sync)
			must(t, err)
			_, err = f.askMode(sync)
			wantKind(t, err, kernel.KindConflict, "asking for the copy as it was")
		})
	}
}

// A host gets exactly the version the owner confirmed, never the old text.
func TestAllowPublishesTheConfirmedVersionToAHost(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://host.test", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	id := kernel.NewID("pr")
	must(t, f.Store.Sharing().CreatePublishRequest(ctx, &sharingdomain.PublishRequest{ID: id, Owner: f.ana,
		SessionID: f.agent.SessionID, MachineID: f.agent.MachineID, Agent: f.agent.Agent, ArtifactID: f.artifact,
		Dest: sharingdomain.DestHost, HostID: h.ID, Version: 1, Status: sharingdomain.RequestOpen, CreatedAt: f.Clock.Now()}))
	remote := &recordingRemote{}
	svc := testService(f, f.Store.Sharing(), remote)
	_, err = f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Plan", Summary: "second", ThreadID: f.artifact, RetryID: "v2",
		Attachments: []library.AttachmentInput{{File: &f.file}}})
	must(t, err)
	_, err = svc.DecidePublish(ctx, f.ana, id, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
	wantKind(t, err, kernel.KindConflict, "the old version")
	if len(remote.created) != 0 {
		t.Fatal("published before the owner confirmed")
	}
	_, err = svc.DecidePublish(ctx, f.ana, id, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 2})
	must(t, err)
	if len(remote.created) != 1 || remote.created[0].Content.Version != 2 || remote.created[0].Content.Summary != "second" {
		t.Fatalf("published %+v", remote.created)
	}
}
