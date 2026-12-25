package sharing_test

import (
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// asking is publishing with the source's switch off: agents ask first.
func (f *fixture) asking(t *testing.T) (string, *sharing.Service, *countingRemote) {
	t.Helper()
	host, svc, remote := f.publishing(t)
	off := false
	_, err := svc.SetHost(ctx, f.ana, host, sharing.ShareHostSettings{AgentsMayPublish: &off})
	must(t, err)
	return host, svc, remote
}

func waitingFor(t *testing.T, svc *sharing.Service, owner kernel.OwnerID) int {
	t.Helper()
	reqs, err := svc.PublishRequests(ctx, owner)
	must(t, err)
	return len(reqs.Requests)
}

// Sharing again what has a live link gives the link: the owner is not asked
// about what they allowed, and an earlier no to the repeat hides nothing.
func TestSharingAgainGivesTheLinkThatIsThere(t *testing.T) {
	f := setup(t)
	_, svc, _ := f.asking(t)
	synced := sharing.AgentShareInput{To: linkHost, Sync: true}
	asked, err := svc.AgentShare(ctx, f.agent, f.artifact, synced)
	must(t, err)
	once, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost) // as before the fix: a second card
	must(t, err)
	made, err := svc.DecidePublish(ctx, f.ana, asked.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
	must(t, err)
	again := func(when string) {
		t.Helper()
		out, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
		must(t, err)
		if out.Status != sharingdomain.SharePublished || out.Link != made.Link || !out.Sync {
			t.Fatalf("%s: %+v, want the link %s", when, out, made.Link)
		}
	}
	_, err = svc.DecidePublish(ctx, f.ana, once.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny, Version: 0})
	must(t, err)
	f.Clock.Advance(time.Minute)
	again("after the yes, and a no to the second card")
	f.publish(t, f.artifact)
	again("after a new version, which the link follows")
	if n := waitingFor(t, svc, f.ana); n != 0 {
		t.Fatalf("%d cards wait for the owner", n)
	}
}

// The owner's own link counts too. A link that doesn't show what the agent
// asks for doesn't: an older version, or one that would not keep up to date.
func TestOnlyALinkThatShowsItIsGiven(t *testing.T) {
	f := setup(t)
	host, svc, _ := f.asking(t)
	own, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
	must(t, err)
	out, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	if out.Link != own.Link || out.Sync || waitingFor(t, svc, f.ana) != 0 {
		t.Fatalf("the owner's link: %+v", out)
	}
	out, err = svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: linkHost, Sync: true})
	must(t, err)
	if out.Status != sharingdomain.ShareWaiting {
		t.Fatalf("asking to keep it up to date: %+v", out)
	}
	f.publish(t, f.artifact)
	out, err = svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	if out.Status != sharingdomain.ShareWaiting {
		t.Fatalf("a newer version than the link shows: %+v", out)
	}
}

// The link that answers a repeat also ends the agent's older request it
// already satisfies: nobody said yes to it, who waits for it hears that it is
// closed, and the artifact can be archived.
func TestTheLinkThatIsThereEndsTheRequestForIt(t *testing.T) {
	f := setup(t)
	_, svc, _ := f.asking(t)
	once, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	synced, err := svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: linkHost, Sync: true})
	must(t, err)
	made, err := svc.DecidePublish(ctx, f.ana, synced.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
	must(t, err)
	again, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	if again.Link != made.Link || waitingFor(t, svc, f.ana) != 0 {
		t.Fatalf("%+v, and %d cards wait", again, waitingFor(t, svc, f.ana))
	}
	req, err := f.Store.Sharing().GetPublishRequest(ctx, f.ana, once.RequestID)
	must(t, err)
	if req.Status != sharingdomain.RequestExpired {
		t.Fatalf("the older request is %s", req.Status)
	}
	events, err := f.Store.Events().ListEventsAfter(ctx, 0, 1000)
	must(t, err)
	if !slices.ContainsFunc(events, func(e eventlogdomain.Event) bool {
		return e.Kind == sharingdomain.EventPublishDecided && e.RefID == once.RequestID
	}) {
		t.Fatal("who waits for the older request isn't woken")
	}
	must(t, f.Library.Archive(ctx, f.agent, f.artifact))
}

// A link that is a single copy answers no request to keep it up to date.
func TestAOneOffLinkLeavesTheRequestToKeepItUpToDate(t *testing.T) {
	f := setup(t)
	_, svc, _ := f.asking(t)
	once, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	synced, err := svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: linkHost, Sync: true})
	must(t, err)
	_, err = svc.DecidePublish(ctx, f.ana, once.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
	must(t, err)
	out, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	state, err := svc.PublishRequestState(ctx, f.agent, synced.RequestID)
	must(t, err)
	if out.Status != sharingdomain.SharePublished || state.Status != sharingdomain.ShareWaiting {
		t.Fatalf("the link: %+v; the request to keep it up to date: %+v", out, state)
	}
}
