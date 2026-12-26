package sharing_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const linkHost = "https://host.test"

// publishing connects a source agents may publish to and returns its id, a
// service that reaches it and what arrived there.
func (f *fixture) publishing(t *testing.T) (string, *sharing.Service, *countingRemote) {
	t.Helper()
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{Name: "Team", URL: linkHost, Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	remote := &countingRemote{}
	return h.ID, testService(f, f.Store.Sharing(), remote), remote
}

func (f *fixture) reader(t *testing.T) library.Actor {
	t.Helper()
	_, a := f.Session(t, f.Machine(t, "laptop"), "reader")
	return a
}

func (f *fixture) level(t *testing.T, l int) {
	t.Helper()
	_, err := f.Permission.SetLevel(ctx, f.ana, l)
	must(t, err)
}

var toHost = sharing.AgentShareInput{To: linkHost}

// An agent publishes what it can open, another agent's work and the owner's
// canvas alike, and nothing it can't.
func TestAgentsPublishWhatTheyCanOpen(t *testing.T) {
	f := setup(t)
	_, svc, remote := f.publishing(t)
	reader := f.reader(t)
	draft, err := f.Library.SaveDraft(ctx, f.ana, library.DraftInput{Title: "Notes", Body: "x"})
	must(t, err)
	canvas, err := f.Library.PublishDraft(ctx, f.ana, library.PublishDraftInput{ID: draft.ID})
	must(t, err)
	f.level(t, permissiondomain.LevelOwnWork)
	for _, id := range []string{f.artifact, canvas.ArtifactID} {
		if _, err := svc.AgentShare(ctx, reader, id, toHost); err == nil {
			t.Fatalf("published %s without being able to open it", id)
		}
	}
	f.level(t, permissiondomain.LevelEverything)
	for _, id := range []string{f.artifact, canvas.ArtifactID} {
		out, err := svc.AgentShare(ctx, reader, id, toHost)
		must(t, err)
		if out.Status != sharingdomain.SharePublished || out.Link == "" || out.Sync {
			t.Fatalf("share of %s: %+v", id, out)
		}
	}
	if remote.count() != 2 {
		t.Fatalf("%d links, want 2", remote.count())
	}
}

// With the source's switch off the agent asks first, and an owner's no holds
// once the switch is on again.
func TestAgentsAskWhereTheSwitchIsOff(t *testing.T) {
	f := setup(t)
	host, svc, remote := f.publishing(t)
	allow := func(on bool) {
		_, err := svc.SetHost(ctx, f.ana, host, sharing.ShareHostSettings{AgentsMayPublish: &on})
		must(t, err)
	}
	allow(false)
	out, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	if out.Status != sharingdomain.ShareWaiting {
		t.Fatalf("with the switch off: %+v", out)
	}
	_, err = svc.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny, Version: 0})
	must(t, err)
	allow(true)
	_, err = svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	wantKind(t, err, kernel.KindForbidden, "publishing what the owner said no to")
	if remote.count() != 0 {
		t.Fatalf("%d links went out", remote.count())
	}
}

// A link made without asking settles a request still waiting for that place.
func TestPublishingClosesTheWaitingRequest(t *testing.T) {
	f := setup(t)
	host, svc, _ := f.publishing(t)
	off, on := false, true
	_, err := svc.SetHost(ctx, f.ana, host, sharing.ShareHostSettings{AgentsMayPublish: &off})
	must(t, err)
	_, err = svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	_, err = svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	_, err = svc.SetHost(ctx, f.ana, host, sharing.ShareHostSettings{AgentsMayPublish: &on})
	must(t, err)
	_, err = svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	reqs, err := svc.PublishRequests(ctx, f.ana)
	must(t, err)
	if len(reqs.Requests) != 1 || reqs.Requests[0].To != "@bao" {
		t.Fatalf("still waiting: %+v", reqs.Requests)
	}
}

// An agent may keep its link up to date, from the start or later, but not
// against the owner's choice for that link.
func TestAgentsKeepTheirLinksUpToDate(t *testing.T) {
	f := setup(t)
	_, svc, remote := f.publishing(t)
	synced := sharing.AgentShareInput{To: linkHost, Sync: true}
	first, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	later, err := svc.AgentShare(ctx, f.agent, f.artifact, synced)
	must(t, err)
	if first.Sync || !later.Sync || later.Link != first.Link {
		t.Fatalf("first %+v, later %+v", first, later)
	}
	f.publish(t, f.artifact)
	if n, err := svc.SyncDue(ctx); err != nil || n != 1 {
		t.Fatalf("synced %d %v", n, err)
	}
	copies, err := svc.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	if copies.Copies[0].Version != 2 {
		t.Fatalf("the link did not follow: %+v", copies.Copies)
	}
	_, err = svc.SetSync(ctx, f.ana, copies.Copies[0].ID, false)
	must(t, err)
	kept, err := svc.AgentShare(ctx, f.agent, f.artifact, synced)
	must(t, err)
	if kept.Sync || kept.Link != first.Link || remote.count() != 1 {
		t.Fatalf("after the owner turned it off: %+v", kept)
	}
	other := f.publish(t, "")
	fresh, err := svc.AgentShare(ctx, f.agent, other, synced)
	must(t, err)
	if !fresh.Sync {
		t.Fatalf("a new link that keeps up to date: %+v", fresh)
	}
}

// A link the owner made is the answer while it shows what the agent wants to
// share, and is never moved on by an agent.
func TestAgentsLeaveTheOwnersLinkAlone(t *testing.T) {
	f := setup(t)
	host, svc, remote := f.publishing(t)
	own, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
	must(t, err)
	_, err = svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	if remote.count() != 1 {
		t.Fatalf("%d links for the same version, want the owner's", remote.count())
	}
	f.publish(t, f.artifact)
	_, err = svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	copies, err := svc.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	i := slices.IndexFunc(copies.Copies, func(c sharing.SentCopy) bool { return c.ID == own.ID })
	if len(copies.Copies) != 2 || copies.Copies[i].Version != 1 {
		t.Fatalf("copies %+v", copies.Copies)
	}
}

// The agents of one computer make only so many links in an hour. Removing
// them doesn't make room, a link that is there still answers, and another
// computer has its own count.
func TestAgentLinksPerHour(t *testing.T) {
	f := setup(t)
	f.level(t, permissiondomain.LevelEverything)
	_, svc, remote := f.publishing(t)
	reader := f.reader(t)
	pc := f.Machine(t, "pc")
	_, one := f.Session(t, pc, "one")
	_, same := f.Session(t, pc, "two")
	for i := range sharingdomain.AgentLinksPerHour {
		who := []library.Actor{one, same}[i%2]
		id := f.artifact
		if i > 0 {
			id = f.publish(t, "")
		}
		_, err := svc.AgentShare(ctx, who, id, toHost)
		must(t, err)
	}
	links, err := svc.AgentLinks(ctx, f.ana)
	must(t, err)
	must(t, svc.RemoveCopy(ctx, f.ana, links.Copies[0].ID))
	next := f.publish(t, "")
	_, err = svc.AgentShare(ctx, same, next, toHost)
	wantKind(t, err, kernel.KindForbidden, "one link too many")
	if kernelFix(err) == "" || remote.count() != sharingdomain.AgentLinksPerHour {
		t.Fatalf("%v, %d links", err, remote.count())
	}
	// One link of the first ones is still there, whichever was removed.
	_, err = svc.AgentShare(ctx, one, links.Copies[1].ArtifactID, toHost)
	must(t, err)
	_, err = svc.AgentShare(ctx, reader, next, toHost)
	must(t, err)
	f.Clock.Advance(time.Hour + time.Second)
	_, err = svc.AgentShare(ctx, same, f.publish(t, ""), toHost)
	must(t, err)
}

// slowRemote holds every copy until released.
type slowRemote struct {
	countingRemote
	arrived chan struct{}
	release chan struct{}
}

func (r *slowRemote) Create(ctx context.Context, c sharing.Conn, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	r.arrived <- struct{}{}
	<-r.release
	return r.countingRemote.Create(ctx, c, in)
}

// Links being made count against the limit too, and two agents publishing
// one artifact at the same moment never make two links.
func TestLinksBeingMadeCount(t *testing.T) {
	f := setup(t)
	_, svc, _ := f.publishing(t)
	for range sharingdomain.AgentLinksPerHour - 1 {
		_, err := svc.AgentShare(ctx, f.agent, f.publish(t, ""), toHost)
		must(t, err)
	}
	slow := &slowRemote{arrived: make(chan struct{}), release: make(chan struct{})}
	svc = testService(f, f.Store.Sharing(), slow)
	var wg sync.WaitGroup
	var first error
	wg.Go(func() { _, first = svc.AgentShare(ctx, f.agent, f.artifact, toHost) })
	<-slow.arrived
	_, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	wantKind(t, err, kernel.KindConflict, "the same link at the same moment")
	_, err = svc.AgentShare(ctx, f.agent, f.publish(t, ""), toHost)
	wantKind(t, err, kernel.KindForbidden, "a link over the limit while the last one is made")
	close(slow.release)
	wg.Wait()
	must(t, first)
}
