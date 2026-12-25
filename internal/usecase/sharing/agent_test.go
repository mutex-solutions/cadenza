package sharing_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Every send to a person waits for the owner's OK and goes out "sent by"
// the agent; a denied one never goes out.
func TestAgentSendsWaitForTheOwner(t *testing.T) {
	f := setup(t)
	_, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{})
	wantKind(t, err, kernel.KindInvalid, "no destination")
	_, err = f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: "Nowhere"})
	wantKind(t, err, kernel.KindNotFound, "an unknown host")
	out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	if out.Status != sharingdomain.ShareWaiting || len(f.shared(t, f.bao)) != 0 {
		t.Fatalf("waiting %+v", out)
	}
	deny, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@chi"})
	must(t, err)
	reqs, err := f.Sharing.PublishRequests(ctx, f.ana)
	must(t, err)
	if len(reqs.Requests) != 2 || reqs.Requests[0].Agent == "" {
		t.Fatalf("requests %+v", reqs)
	}
	allowed, err := f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharingdomain.PublishAllow, 0)
	must(t, err)
	items := f.shared(t, f.bao)
	if allowed.Status != sharingdomain.CopyPending || len(items) != 1 || items[0].SentBy != "Claude Code" {
		t.Fatalf("allowed %+v %+v", allowed, items)
	}
	denied, err := f.Sharing.DecidePublish(ctx, f.ana, deny.RequestID, sharingdomain.PublishDeny, 0)
	must(t, err)
	if denied.Status != sharingdomain.RequestDenied || len(f.shared(t, f.chi)) != 0 {
		t.Fatalf("denied %+v", denied)
	}
	_, err = f.Sharing.DecidePublish(ctx, f.ana, deny.RequestID, sharingdomain.PublishAllow, 0)
	wantKind(t, err, kernel.KindConflict, "answering twice")
}

// If carrying out an allowed publish or send fails, the request stays open
// so it can be tried again instead of being marked allowed for nothing.
func TestAllowedPublishFailureLeavesTheRequestOpen(t *testing.T) {
	f := setup(t)
	out := f.ask(t, f.agent, "")
	failing := sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: noCopies{f.Library}, Accounts: f.Accounts,
		Clock: f.Clock, Publisher: f.Bus, BaseURL: f.BaseURL})
	_, err := failing.DecidePublish(ctx, f.ana, out.RequestID, sharingdomain.PublishAllow, 0)
	wantKind(t, err, kernel.KindUnavailable, "an allow whose copy fails")
	if got := f.waiting(t); got.ID != out.RequestID {
		t.Fatalf("the failed request was marked answered: %+v", got)
	}
	_, err = f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharingdomain.PublishAllow, 0)
	must(t, err)
}

// noCopies can't read an original to copy it.
type noCopies struct{ sharing.Artifacts }

func (noCopies) Snapshot(context.Context, kernel.OwnerID, string, int) (library.Snapshot, error) {
	return library.Snapshot{}, kernel.Unavailable("no copy today")
}

// Deleting an artifact closes the requests to share it, and undoing a no
// can't bring one back: the owner could neither see nor share what it asks
// for. The same holds once the deleted artifact is purged.
func TestDeletedOriginalLeavesNoRequest(t *testing.T) {
	for _, denied := range []bool{false, true} {
		for _, purged := range []bool{false, true} {
			t.Run(fmt.Sprintf("denied %v, purged %v", denied, purged), func(t *testing.T) {
				f := setup(t)
				out := f.ask(t, f.agent, "")
				if denied {
					_, err := f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharingdomain.PublishDeny, 0)
					must(t, err)
				}
				must(t, f.Library.Delete(ctx, f.ana, f.artifact))
				if purged {
					f.Clock.Advance(library.DeleteGrace)
					_, err := f.Library.Sweep(ctx)
					must(t, err)
				}
				wantKind(t, f.Sharing.UndoPublishDecision(ctx, f.ana, out.RequestID), kernel.KindConflict, "undo without the original")
				_, err := f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharingdomain.PublishAllow, 0)
				wantKind(t, err, kernel.KindConflict, "allowing it")
				reqs, err := f.Sharing.PublishRequests(ctx, f.ana)
				must(t, err)
				if len(reqs.Requests) != 0 {
					t.Fatalf("still waiting: %+v", reqs.Requests)
				}
			})
		}
	}
}

// One session may have only so many requests waiting.
func TestAgentRequestsPerSession(t *testing.T) {
	f := setup(t)
	for i := range sharingdomain.MaxOpenPerSession {
		_, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: fmt.Sprintf("p%d@people.test", i)})
		must(t, err)
	}
	_, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	wantKind(t, err, kernel.KindForbidden, "one request too many")
}

// Asking again for the same thing returns the request already waiting, and
// the agent that asked reads its answer; the list names the artifact.
func TestRepeatedAgentShareKeepsOneRequest(t *testing.T) {
	f := setup(t)
	first, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	again, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@Bao"})
	must(t, err)
	reqs, err := f.Sharing.PublishRequests(ctx, f.ana)
	must(t, err)
	if again.RequestID != first.RequestID || again.Status != sharingdomain.ShareWaiting || len(reqs.Requests) != 1 {
		t.Fatalf("again %+v, first %+v, requests %+v", again, first, reqs.Requests)
	}
	if reqs.Requests[0].Title != "Plan" {
		t.Fatalf("title %q, want the artifact's", reqs.Requests[0].Title)
	}
	state, err := f.Sharing.PublishRequestState(ctx, f.agent, first.RequestID)
	must(t, err)
	if state.Status != sharingdomain.ShareWaiting || state.RequestID != first.RequestID {
		t.Fatalf("state %+v", state)
	}
	_, other := f.Session(t, f.Machine(t, "laptop"), "session-2")
	_, err = f.Sharing.PublishRequestState(ctx, other, first.RequestID)
	wantKind(t, err, kernel.KindNotFound, "another session's request")
	_, err = f.Sharing.PublishRequestState(ctx, f.agent, "pr_missing")
	wantKind(t, err, kernel.KindNotFound, "a missing request")

	allowed, err := f.Sharing.DecidePublish(ctx, f.ana, first.RequestID, sharingdomain.PublishAllow, 0)
	must(t, err)
	state, err = f.Sharing.PublishRequestState(ctx, f.agent, first.RequestID)
	must(t, err)
	if state.Status != allowed.Status || state.Status == sharingdomain.ShareWaiting {
		t.Fatalf("state after allow %+v, allowed %+v", state, allowed)
	}
	// The copy is there: sharing once more sends nothing and asks nothing.
	after, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	reqs, err = f.Sharing.PublishRequests(ctx, f.ana)
	must(t, err)
	if after.Status != allowed.Status || after.RequestID != "" || len(reqs.Requests) != 0 || len(f.shared(t, f.bao)) != 1 {
		t.Fatalf("after %+v, requests %+v", after, reqs.Requests)
	}
}

// Two sessions asking for the same share have one request, and both follow
// it to its answer. A session follows only what it may read: one that no
// longer may gets "not found".
func TestSessionsAskingForTheSameShareFollowOneRequest(t *testing.T) {
	f := setup(t)
	level := func(l int) {
		_, err := f.Permission.SetLevel(ctx, f.ana, l)
		must(t, err)
	}
	level(permissiondomain.LevelAllAgents)
	_, other := f.Session(t, f.Machine(t, "vm2"), "session-2")
	first, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	second, err := f.Sharing.AgentShare(ctx, other, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	if second != first {
		t.Fatalf("second %+v, first %+v", second, first)
	}
	want := func(status string) {
		t.Helper()
		for _, a := range []library.Actor{f.agent, other} {
			if state, err := f.Sharing.PublishRequestState(ctx, a, first.RequestID); err != nil || state.Status != status {
				t.Fatalf("session %s: %+v %v, want %s", a.SessionID, state, err, status)
			}
		}
	}
	want(sharingdomain.ShareWaiting)

	level(permissiondomain.LevelOwnWork)
	_, err = f.Sharing.PublishRequestState(ctx, other, first.RequestID)
	wantKind(t, err, kernel.KindNotFound, "a request about an artifact it may not read")
	state, err := f.Sharing.PublishRequestState(ctx, f.agent, first.RequestID)
	must(t, err)
	if state.Status != sharingdomain.ShareWaiting {
		t.Fatalf("the first session's state %+v", state)
	}

	level(permissiondomain.LevelAllAgents)
	_, err = f.Sharing.DecidePublish(ctx, f.ana, first.RequestID, sharingdomain.PublishDeny, 0)
	must(t, err)
	f.Clock.Advance(sharingdomain.UndoWindow)
	want(sharingdomain.ShareDenied)
}

// After a no the agent reads denied, and asking again is refused without a
// new request.
func TestDeniedAgentShareStaysDenied(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@chi"})
	must(t, err)
	_, err = f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharingdomain.PublishDeny, 0)
	must(t, err)
	f.Clock.Advance(sharingdomain.UndoWindow)
	state, err := f.Sharing.PublishRequestState(ctx, f.agent, out.RequestID)
	must(t, err)
	if state.Status != sharingdomain.ShareDenied {
		t.Fatalf("state %+v, want denied", state)
	}
	_, err = f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@chi"})
	wantKind(t, err, kernel.KindForbidden, "asking again after a no")
	reqs, err := f.Sharing.PublishRequests(ctx, f.ana)
	must(t, err)
	if len(reqs.Requests) != 0 {
		t.Fatalf("a new request after a no: %+v", reqs.Requests)
	}
	// Somewhere else is a different ask.
	_, err = f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
}

// An agent publishing its own work twice to the same host gets the same
// link: one public copy, not two.
func TestRepeatedAgentPublishKeepsOneLink(t *testing.T) {
	f := setup(t)
	_, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://host.test", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	remote := &countingRemote{}
	svc := testService(f, f.Store.Sharing(), remote)
	first, err := svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: "https://host.test"})
	must(t, err)
	again, err := svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: "https://host.test"})
	must(t, err)
	copies, err := svc.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	if first.Status != sharingdomain.SharePublished || first.Link == "" || again != first || remote.count() != 1 || len(copies.Copies) != 1 {
		t.Fatalf("first %+v, again %+v, %d created, copies %+v", first, again, remote.count(), copies.Copies)
	}
	// A new version goes into the same copy.
	f.publish(t, f.artifact)
	newer, err := svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: "https://host.test"})
	must(t, err)
	copies, err = svc.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	if newer != first || remote.count() != 1 || len(copies.Copies) != 1 || copies.Copies[0].Version != 2 {
		t.Fatalf("newer %+v, %d created, copies %+v", newer, remote.count(), copies.Copies)
	}
}
