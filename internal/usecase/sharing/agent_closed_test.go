package sharing_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// checked is a source where agents ask first, unless they may publish there,
// with what its pages answer: remote for a change, check for a look.
func (f *fixture) checked(t *testing.T, mayPublish bool) (host string, svc *sharing.Service, remote *goneRemote, check *links) {
	t.Helper()
	host, _, _ = f.asking(t)
	remote, check = &goneRemote{}, &links{}
	svc = sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: f.Files, Remote: remote, LinkChecker: check,
		Renderer: testkit.Markdown{}, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: f.BaseURL, AllowLoopback: true})
	_, err := svc.SetHost(ctx, f.ana, host, sharing.ShareHostSettings{AgentsMayPublish: &mayPublish})
	must(t, err)
	return host, svc, remote, check
}

// wantAsked shares again: the owner is asked instead of a dead link given, and
// their yes makes a new page.
func (f *fixture) wantAsked(t *testing.T, svc *sharing.Service, remote *goneRemote) {
	t.Helper()
	out, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	if out.Status != sharingdomain.ShareWaiting || out.Link != "" {
		t.Fatalf("sharing again: %+v, want the owner to be asked", out)
	}
	_, err = svc.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
	must(t, err)
	if remote.count() != 2 {
		t.Fatalf("allowed: %d pages made, want a second one", remote.count())
	}
}

// linkMakers are the ways a public link comes to be where agents ask first.
var linkMakers = map[string]func(*testing.T, *fixture, *sharing.Service, string){
	"allowed": func(t *testing.T, f *fixture, svc *sharing.Service, _ string) {
		req, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
		must(t, err)
		_, err = svc.DecidePublish(ctx, f.ana, req.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
		must(t, err)
	},
	"the owner's": func(t *testing.T, f *fixture, svc *sharing.Service, host string) {
		_, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
		must(t, err)
	},
}

// A public copy that was taken down is not the one an agent asks for, whether
// an agent's request or the owner made it, and wherever that is known.
func TestATakenDownLinkIsNotGiven(t *testing.T) {
	for by, makeLink := range linkMakers {
		t.Run(by+", as its source said before", func(t *testing.T) {
			f := setup(t)
			host, svc, remote, _ := f.checked(t, false)
			makeLink(t, f, svc, host)
			rows, err := f.Store.Sharing().ListActiveSent(ctx, f.ana, f.artifact)
			must(t, err)
			must(t, f.Store.Sharing().SetSentTakenDown(ctx, f.ana, rows[0].ID, true))
			f.wantAsked(t, svc, remote)
		})
		t.Run(by+", as its source says now", func(t *testing.T) {
			f := setup(t)
			host, svc, remote, check := f.checked(t, false)
			makeLink(t, f, svc, host)
			check.state = sharing.LinkTakenDown
			f.wantAsked(t, svc, remote)
		})
	}
	t.Run("on this server", func(t *testing.T) {
		f := setup(t)
		h, err := f.Sharing.PublishHere(ctx, f.ana)
		must(t, err)
		off := false
		_, err = f.Sharing.SetHost(ctx, f.ana, h.ID, sharing.ShareHostSettings{AgentsMayPublish: &off})
		must(t, err)
		sent, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
		must(t, err)
		rep := f.takeDown(t, sent.Link)
		again := sharing.AgentShareInput{To: h.Name}
		out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, again)
		must(t, err)
		if out.Status != sharingdomain.ShareWaiting {
			t.Fatalf("taken down: %+v", out)
		}
		_, err = f.Legal.Decide(ctx, rep.ID, legal.DecideReportInput{Action: legal.ActionRestore})
		must(t, err)
		out, err = f.Sharing.AgentShare(ctx, f.agent, f.artifact, again)
		must(t, err)
		if out.Link != sent.Link {
			t.Fatalf("restored: %+v, want %s", out, sent.Link)
		}
	})
}

// Where agents publish without asking, a page an admin took down is not made
// again behind the owner's back, and its link is not called published. The
// same goes for the request that made it.
func TestAgentsHearThatTheirPageWasTakenDown(t *testing.T) {
	wantDown := func(t *testing.T, out sharing.AgentShareOutput, err error) {
		t.Helper()
		if !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "took this page down") {
			t.Fatalf("%+v, %v", out, err)
		}
	}
	for _, agents := range []bool{true, false} {
		t.Run(fmt.Sprintf("made by an agent: %v", agents), func(t *testing.T) {
			f := setup(t)
			host, svc, remote, check := f.checked(t, true)
			var err error
			if agents {
				_, err = svc.AgentShare(ctx, f.agent, f.artifact, toHost)
			} else {
				_, err = svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
			}
			must(t, err)
			check.state = sharing.LinkTakenDown
			out, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
			wantDown(t, out, err)
			if remote.count() != 1 {
				t.Fatalf("%d pages made", remote.count())
			}
		})
	}
	t.Run("the request", func(t *testing.T) {
		f := setup(t)
		_, svc, _, check := f.checked(t, false)
		req, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
		must(t, err)
		_, err = svc.DecidePublish(ctx, f.ana, req.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
		must(t, err)
		check.state = sharing.LinkTakenDown
		out, err := svc.PublishRequestState(ctx, f.agent, req.RequestID)
		wantDown(t, out, err)
	})
}

// Once the admin restores the page, its source says so at the agent's next
// share, and the link is given again, also when the page itself can't be
// asked. The "sent" of an older source is what it says of a page that is
// down too, so there the agent still hears of the takedown.
func TestARestoredLinkIsGivenAgain(t *testing.T) {
	f := setup(t)
	_, svc, remote, _ := f.checked(t, true)
	made, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	rows, err := f.Store.Sharing().ListActiveSent(ctx, f.ana, f.artifact)
	must(t, err)
	must(t, f.Store.Sharing().SetSentTakenDown(ctx, f.ana, rows[0].ID, true))
	out, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	if !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "took this page down") {
		t.Fatalf("an older source: %+v, %v", out, err)
	}
	remote.keepsIDs = true
	out, err = svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	if out.Link != made.Link || remote.count() != 1 {
		t.Fatalf("%+v, %d pages made", out, remote.count())
	}
}

// A page its source says is gone is not given as published: the owner is
// asked. One that is hidden, or can't be looked at, may be back: it stays.
func TestAGoneLinkIsNotGiven(t *testing.T) {
	for by, makeLink := range linkMakers {
		t.Run(by, func(t *testing.T) {
			f := setup(t)
			host, svc, remote, check := f.checked(t, false)
			makeLink(t, f, svc, host)
			for _, may := range []links{{state: sharing.LinkUnknown}, {state: sharing.LinkHidden}, {state: sharing.LinkGone, err: kernel.Unavailable("no answer")}} {
				*check = may
				out, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
				must(t, err)
				if out.Status != sharingdomain.SharePublished || out.Link == "" || waitingFor(t, svc, f.ana) != 0 {
					t.Fatalf("%+v: %+v, want the link", may, out)
				}
			}
			remote.gone, *check = true, links{state: sharing.LinkGone}
			f.wantAsked(t, svc, remote)
		})
	}
}

// Where agents publish without asking, the owner's gone link is not given
// either: the agent makes a new one.
func TestAGoneLinkOfTheOwnerIsReplacedByAnAgents(t *testing.T) {
	f := setup(t)
	host, svc, remote, check := f.checked(t, true)
	_, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
	must(t, err)
	check.state = sharing.LinkGone
	out, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	if out.Status != sharingdomain.SharePublished || remote.count() != 2 {
		t.Fatalf("%+v, %d pages made", out, remote.count())
	}
}
