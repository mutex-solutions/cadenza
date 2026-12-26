package sharing_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// What else can happen to a copy whose answer was lost: an agent or the owner
// shares it again, it is removed, or its source changes meanwhile.

// lostPublish publishes the fixture's artifact and loses the answer.
func lostPublish(t *testing.T, f *fixture, home *sharing.Service, w *across, host sharing.ShareHost) sharing.SentCopy {
	t.Helper()
	w.lose = 1
	_, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
	wantKind(t, err, kernel.KindUnavailable, "a publish whose answer was lost")
	return copiesOf(t, home, f)[0]
}

// lostAllow allows an agent's request and loses the answer; it returns the request's id.
func lostAllow(t *testing.T, f *fixture, home *sharing.Service, w *across, in sharing.AgentShareInput) string {
	t.Helper()
	req, err := home.AgentShare(ctx, f.agent, f.artifact, in)
	must(t, err)
	w.lose = 1
	_, err = home.DecidePublish(ctx, f.ana, req.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	wantKind(t, err, kernel.KindUnavailable, "an Allow whose answer was lost")
	return req.RequestID
}

func agentsAsk(t *testing.T, f *fixture, home *sharing.Service, host sharing.ShareHost) {
	t.Helper()
	_, err := home.SetHost(ctx, f.ana, host.ID, sharing.ShareHostSettings{AgentsMayPublish: new(false)})
	must(t, err)
}

// heldPageUp says whether any page the source made is still up.
func heldPageUp(t *testing.T, f *fixture, w *across) bool {
	t.Helper()
	for id := range w.made {
		c, err := f.Store.Sharing().GetCopy(ctx, id)
		must(t, err)
		if f.pageUp("/p/" + c.Slug) {
			return true
		}
	}
	return false
}

// "published" with no link, and no question to the source, is no answer.
func TestAgentSharingAgainFinishesACopyThatWasNotConfirmed(t *testing.T) {
	f, home, w, host := twoServers(t)
	w.deny = kernel.Unavailable("can't reach the source")
	in := sharing.AgentShareInput{To: host.Name}
	_, err := home.AgentShare(ctx, f.agent, f.artifact, in)
	wantKind(t, err, kernel.KindUnavailable, "an agent's publish that never arrived")
	w.deny = nil
	f.publish(t, f.artifact) // a newer version doesn't get in the way
	out, err := home.AgentShare(ctx, f.agent, f.artifact, in)
	must(t, err)
	if out.Link == "" || !f.pageUp(out.Link) {
		t.Fatalf("the agent was told %+v, and the source holds %d pages", out, len(w.made))
	}
}

func TestOwnerSharingFinishesAnAgentsCopyThatWasNotConfirmed(t *testing.T) {
	f, home, w, host := twoServers(t)
	w.lose = 1
	_, err := home.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: host.Name})
	wantKind(t, err, kernel.KindUnavailable, "an agent's publish whose answer was lost")
	_, err = home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
	must(t, err)
	if list := copiesOf(t, home, f); len(list) != 1 || len(w.made) != 1 || list[0].SentBy != "" {
		t.Fatalf("%d pages there and %+v listed, want one of each, the owner's", len(w.made), list)
	}
}

func TestAgentFinishingTheOwnersCopyLeavesItTheOwners(t *testing.T) {
	f, home, w, host := twoServers(t)
	lostPublish(t, f, home, w, host)
	_, err := home.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: host.Name, Sync: true})
	must(t, err)
	if list := copiesOf(t, home, f); len(list) != 1 || list[0].SentBy != "" || list[0].Sync != sharingdomain.SyncManual {
		t.Fatalf("listed %+v, want the owner's copy that doesn't follow new versions", list)
	}
}

func TestSendingItYourselfFinishesAnAllowedSend(t *testing.T) {
	f, home, w, host := twoServers(t)
	req := lostAllow(t, f, home, w, sharing.AgentShareInput{ToPerson: "@bao", Host: host.ID})
	_, err := home.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "Bao ", HostID: host.ID})
	must(t, err)
	_, err = home.DecidePublish(ctx, f.ana, req, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	must(t, err)
	if list := copiesOf(t, home, f); len(list) != 1 || len(w.made) != 1 || len(w.sentIDs) != 2 {
		t.Fatalf("%d copies there after %d calls, listed %+v", len(w.made), len(w.sentIDs), list)
	}
}

// The yes finished a copy the owner had tried to publish: the agent that
// asked still gets its link, and asking again makes no new request.
func TestAgentGetsTheLinkOfTheCopyItsYesFinished(t *testing.T) {
	f, home, w, host := twoServers(t)
	agentsAsk(t, f, home, host)
	lostPublish(t, f, home, w, host)
	in := sharing.AgentShareInput{To: host.Name}
	req, err := home.AgentShare(ctx, f.agent, f.artifact, in)
	must(t, err)
	_, err = home.DecidePublish(ctx, f.ana, req.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	must(t, err)
	got, err := home.PublishRequestState(ctx, f.agent, req.RequestID)
	must(t, err)
	again, err := home.AgentShare(ctx, f.agent, f.artifact, in)
	must(t, err)
	if len(w.made) != 1 || got.Link == "" || again.Status != sharingdomain.SharePublished || again.Link != got.Link {
		t.Fatalf("%d pages; the agent was told %+v, then %+v", len(w.made), got, again)
	}
}

// Removing a copy ends it for good on its source, so a later yes makes a new one.
func TestAllowAfterItsCopyWasRemovedMakesANewOne(t *testing.T) {
	f, home, w, host := twoServers(t)
	agentsAsk(t, f, home, host)
	req := lostAllow(t, f, home, w, sharing.AgentShareInput{To: host.Name})
	must(t, home.RemoveCopy(ctx, f.ana, copiesOf(t, home, f)[0].ID))
	got, err := home.DecidePublish(ctx, f.ana, req, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	must(t, err)
	if got.Link == "" || !f.pageUp(got.Link) {
		t.Fatalf("Allow answered %+v", got)
	}
	state, err := home.PublishRequestState(ctx, f.agent, req)
	must(t, err)
	if state.Link != got.Link {
		t.Fatalf("the agent was told %+v, want %s", state, got.Link)
	}
}

// "Not sent" is only true once the copy that may have arrived is gone.
func TestNoToASendThatMayHaveArrivedTakesItBack(t *testing.T) {
	f, home, w, host := twoServers(t)
	req := lostAllow(t, f, home, w, sharing.AgentShareInput{ToPerson: "@bao", Host: host.ID})
	_, err := home.DecidePublish(ctx, f.ana, req, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny, Version: 0})
	must(t, err)
	if n := len(f.shared(t, f.bao)); n != 0 {
		t.Fatalf("bao has %d requests after the no", n)
	}
	must(t, home.UndoPublishDecision(ctx, f.ana, req))
	_, err = home.DecidePublish(ctx, f.ana, req, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	must(t, err)
	if n := len(f.shared(t, f.bao)); n != 1 {
		t.Fatalf("bao has %d requests after the no was undone and allowed", n)
	}
}

func TestNoStandsWhenTheCopyCantBeTakenBackNow(t *testing.T) {
	f, home, w, host := twoServers(t)
	req := lostAllow(t, f, home, w, sharing.AgentShareInput{ToPerson: "@bao", Host: host.ID})
	w.away = true
	_, err := home.DecidePublish(ctx, f.ana, req, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny, Version: 0})
	wantKind(t, err, kernel.KindUnavailable, "a no whose copy can't be taken back")
	if !strings.Contains(err.Error(), "may have arrived") {
		t.Fatalf("the owner was told %v", err)
	}
	// Until the owner can no longer press Undo the agent is told it waits.
	f.Clock.Advance(sharingdomain.UndoWindow)
	got, err := home.PublishRequestState(ctx, f.agent, req)
	must(t, err)
	if list := copiesOf(t, home, f); got.Status != sharingdomain.ShareDenied || list[0].State != sharingdomain.CopyUnconfirmed {
		t.Fatalf("the agent was told %+v and the sender lists %+v", got, list)
	}
}

func TestSharingAgainLearnsThatThePageWasTakenDown(t *testing.T) {
	f, home, w, host := twoServers(t)
	lostPublish(t, f, home, w, host)
	f.Sharing.UseTakedowns(func(string) bool { return true })
	c, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
	must(t, err)
	if list := copiesOf(t, home, f); c.State != sharingdomain.CopyTakenDown || list[0].State != sharingdomain.CopyTakenDown {
		t.Fatalf("the source said taken down; the answer is %q and the list says %q", c.State, list[0].State)
	}
}

// The page was removed on its source: the old id is spent there.
func TestSharingAgainAfterItsSourceRemovedThePageMakesANewOne(t *testing.T) {
	f, home, w, host := twoServers(t)
	lost := lostPublish(t, f, home, w, host)
	for id := range w.made {
		c, err := f.Store.Sharing().GetCopy(ctx, id)
		must(t, err)
		must(t, f.Sharing.RemovePublic(ctx, f.ana, c.Slug))
	}
	c, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
	must(t, err)
	if c.ID == lost.ID || !f.pageUp(c.Link) {
		t.Fatalf("published %+v after %s was removed on its source", c, lost.ID)
	}
	for _, x := range copiesOf(t, home, f) {
		if x.ID == lost.ID && x.State != sharingdomain.CopyRemoved {
			t.Fatalf("the removed page is listed as %q", x.State)
		}
	}
}

func TestKeepUpToDateIsRefusedForACopyThatWasNotConfirmed(t *testing.T) {
	f, home, w, host := twoServers(t)
	c := lostPublish(t, f, home, w, host)
	for _, on := range []bool{true, false} {
		_, err := home.SetSync(ctx, f.ana, c.ID, on)
		wantKind(t, err, kernel.KindConflict, "Keep up to date on a copy that was not confirmed")
	}
	if got := copiesOf(t, home, f)[0]; got != c {
		t.Fatalf("stored %+v, want %+v", got, c)
	}
}

// Only the key a copy was asked for with can finish or remove it.
func TestAnotherHostKeyIsRefusedWhileACopyIsNotConfirmed(t *testing.T) {
	f, home, w, host := twoServers(t)
	c := lostPublish(t, f, home, w, host)
	key, err := f.Sharing.AddHostKey(ctx, f.ana, "Replacement")
	must(t, err)
	_, err = home.SetHost(ctx, f.ana, host.ID, sharing.ShareHostSettings{Key: &key.Key})
	wantKind(t, err, kernel.KindConflict, "another key while a copy waits for the old one")
	_, err = home.SetHost(ctx, f.ana, host.ID, sharing.ShareHostSettings{Name: new("Work")})
	must(t, err)
	must(t, home.RemoveCopy(ctx, f.ana, c.ID))
	if heldPageUp(t, f, w) {
		t.Fatal("the page is up after it was removed")
	}
	_, err = home.SetHost(ctx, f.ana, host.ID, sharing.ShareHostSettings{Key: &key.Key})
	must(t, err)
}

// The key changes after a publish read it: the copy is not asked for with the old one.
func TestPublishStopsWhenTheHostKeyChangedMeanwhile(t *testing.T) {
	f, home, w, host := twoServers(t)
	key, err := f.Sharing.AddHostKey(ctx, f.ana, "Replacement")
	must(t, err)
	w.beforeAnswer = func() {
		_, err := home.SetHost(ctx, f.ana, host.ID, sharing.ShareHostSettings{Key: &key.Key})
		must(t, err)
	}
	_, err = home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
	wantKind(t, err, kernel.KindConflict, "a publish with a key that was replaced")
	if len(w.sentIDs) != 0 || len(copiesOf(t, home, f)) != 0 {
		t.Fatalf("the source was asked %d times, listed %+v", len(w.sentIDs), copiesOf(t, home, f))
	}
}

// Its source would answer "nothing there" and then get the copy.
func TestRemovingACopyWhileItIsMadeIsRefused(t *testing.T) {
	f, home, w, host := twoServers(t)
	w.lose = 1
	w.arrived, w.hold = make(chan struct{}), make(chan struct{})
	done := make(chan error)
	go func() {
		_, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
		done <- err
	}()
	<-w.arrived
	id := copiesOf(t, home, f)[0].ID
	removeErr := home.RemoveCopy(ctx, f.ana, id)
	_, deleteErr := home.DeleteWithCopies(ctx, f.ana, f.artifact)
	close(w.hold)
	wantKind(t, <-done, kernel.KindUnavailable, "the publish whose answer was lost")
	wantKind(t, removeErr, kernel.KindConflict, "removing a copy that is being made")
	wantKind(t, deleteErr, kernel.KindConflict, "deleting with a copy that is being made")
	must(t, home.RemoveCopy(ctx, f.ana, id))
	if heldPageUp(t, f, w) {
		t.Fatal("the page is up after it was removed")
	}
}

func TestSecondPublishAtTheSameMomentIsRefused(t *testing.T) {
	f, home, w, host := twoServers(t)
	w.arrived, w.hold = make(chan struct{}), make(chan struct{})
	done := make(chan error)
	go func() {
		_, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID, Sync: true})
		done <- err
	}()
	<-w.arrived
	f.publish(t, f.artifact)
	_, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
	close(w.hold)
	must(t, <-done)
	wantKind(t, err, kernel.KindConflict, "a second publish while the first is under way")
	if list := copiesOf(t, home, f); len(list) != 1 || list[0].Version != 1 || list[0].Sync != sharingdomain.SyncAuto {
		t.Fatalf("listed %+v, want version 1 that follows new versions", list)
	}
}

// Closing the tab doesn't lose the answer.
func TestPublishIsFinishedWhenWhoeverAskedWentAway(t *testing.T) {
	f, home, w, host := twoServers(t)
	w.arrived, w.hold = make(chan struct{}), make(chan struct{})
	asking, leave := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = home.Publish(asking, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID}) // nobody waits for this answer
	}()
	<-w.arrived
	leave()
	close(w.hold)
	<-done
	if list := copiesOf(t, home, f); len(list) != 1 || list[0].State != sharingdomain.CopyPublic {
		t.Fatalf("listed %+v, want a public link", list)
	}
}

// 200 letters fit, in any language: a title is counted as the library counts it.
func TestALongVietnameseTitleCanBeShared(t *testing.T) {
	f, home, _, host := twoServers(t)
	out, err := f.Library.Show(ctx, f.agent, library.ShowInput{Title: strings.Repeat("ế", library.MaxTitle), Summary: "x",
		RetryID: "r-long", Attachments: []library.AttachmentInput{{File: &f.file}}})
	must(t, err)
	_, err = home.Publish(ctx, f.ana, out.ThreadID, sharing.PublishInput{HostID: host.ID})
	must(t, err)
}

// An agent that publishes where a copy was not confirmed finishes that copy
// and gets its link, whoever asked for it first and whatever version it held.
func TestAgentGetsTheLinkOfACopyThatWasNotConfirmed(t *testing.T) {
	for name, first := range map[string]func(*testing.T, *fixture, *sharing.Service, *across, sharing.ShareHost){
		"the owner's": func(t *testing.T, f *fixture, home *sharing.Service, w *across, host sharing.ShareHost) {
			lostPublish(t, f, home, w, host)
		},
		"its own": func(t *testing.T, f *fixture, home *sharing.Service, w *across, host sharing.ShareHost) {
			w.lose = 1
			_, err := home.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: host.Name})
			wantKind(t, err, kernel.KindUnavailable, "an agent's publish whose answer was lost")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, home, w, host := twoServers(t)
			first(t, f, home, w, host)
			out, err := home.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: host.Name})
			must(t, err)
			list := copiesOf(t, home, f)
			if out.Link == "" || !f.pageUp(out.Link) || len(list) != 1 || len(w.made) != 1 || list[0].State == sharingdomain.CopyUnconfirmed {
				t.Fatalf("the agent was told %+v, %d pages there, listed %+v", out, len(w.made), list)
			}
		})
	}
}
