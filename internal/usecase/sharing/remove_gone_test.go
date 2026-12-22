package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Removing a link, and taking a public page down, when the source that sent
// the page is no longer connected.

// link publishes Ana's artifact on this server and returns the sent copy,
// its host and the page's slug.
func (f *fixture) link(t *testing.T) (sharing.SentCopy, sharing.ShareHost, string) {
	t.Helper()
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	c, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	_, slug, _ := strings.Cut(c.Link, "/p/")
	return c, h, slug
}

func (f *fixture) wantRemoved(t *testing.T, id string) {
	t.Helper()
	list, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	for _, c := range list.Copies {
		if c.ID == id && c.State == sharingdomain.CopyRemoved {
			return
		}
	}
	t.Fatalf("copy %s is not removed in %+v", id, list.Copies)
}

func TestRemoveLinkAfterItsSourceWasRemoved(t *testing.T) {
	f := setup(t)
	c, h, slug := f.link(t)
	must(t, f.Sharing.RemoveHost(ctx, f.ana, h.ID))
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, c.ID))
	f.wantRemoved(t, c.ID)
	_, err := f.Sharing.PublicCopy(ctx, slug)
	wantKind(t, err, kernel.KindNotFound, "the page of a removed link")
}

func TestRemoveLinkAfterTheSourceDisconnected(t *testing.T) {
	f := setup(t)
	c, _, slug := f.link(t)
	keys, err := f.Store.Sharing().ListHostKeys(ctx, f.ana)
	must(t, err)
	if len(keys) != 1 {
		t.Fatalf("keys %+v", keys)
	}
	must(t, f.Sharing.RemoveHostKey(ctx, f.ana, keys[0].ID))
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, c.ID))
	f.wantRemoved(t, c.ID)
	_, err = f.Sharing.PublicCopy(ctx, slug)
	wantKind(t, err, kernel.KindNotFound, "the page of a removed link")
}

// A page held by a source that is gone can't be reached: the link is
// forgotten here without an error, and nobody else's page is touched.
func TestRemoveLinkHeldElsewhereIsForgotten(t *testing.T) {
	f := setup(t)
	_, _, slug := f.link(t)
	theirs, err := f.Sharing.PublicCopy(ctx, slug)
	must(t, err)
	sent := sharingdomain.NewSent(sharingdomain.Original{Owner: f.bao, ArtifactID: f.artifact, Title: "Plan", Version: 1},
		sharingdomain.AudiencePublic, false, f.Clock.Now())
	sent.HostID, sent.RemoteID, sent.Link = "h_gone", theirs.ID, "https://elsewhere.test/p/x"
	must(t, f.Store.Sharing().CreateSent(ctx, sent))
	must(t, f.Sharing.RemoveCopy(ctx, f.bao, sent.ID))
	got, err := f.Store.Sharing().GetSent(ctx, f.bao, sent.ID)
	must(t, err)
	if !got.Removed() {
		t.Fatal("the link was not forgotten")
	}
	if _, err := f.Sharing.PublicCopy(ctx, slug); err != nil {
		t.Fatalf("another account's page went down: %v", err)
	}
}

// The error for a source that is gone names no id.
func TestMissingSourceErrorIsPlain(t *testing.T) {
	f := setup(t)
	_, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: "h_missing"})
	wantKind(t, err, kernel.KindNotFound, "a missing source")
	if strings.Contains(err.Error(), "h_missing") {
		t.Fatalf("the error shows an id: %v", err)
	}
}

// The account a page was published to takes it down on the server that
// holds it, and so does an admin; nobody else can.
func TestPageOwnerOrAdminTakesAPublicPageDown(t *testing.T) {
	f := setup(t)
	_, _, slug := f.link(t)
	held, err := f.Sharing.PublicCopy(ctx, slug)
	must(t, err)
	must(t, f.Accounts.SetRole(ctx, f.ana, f.chi, account.RoleAdmin))
	for who, want := range map[kernel.OwnerID]bool{f.ana: true, f.chi: true, f.bao: false, "": false} {
		if ok, err := f.Sharing.MayRemovePublic(ctx, who, held); err != nil || ok != want {
			t.Fatalf("may %q remove: %t %v, want %t", who, ok, err, want)
		}
	}
	wantKind(t, f.Sharing.RemovePublic(ctx, f.bao, slug), kernel.KindNotFound, "someone else's page")
	if _, err := f.Sharing.PublicCopy(ctx, slug); err != nil {
		t.Fatalf("the page went down: %v", err)
	}
	must(t, f.Sharing.RemovePublic(ctx, f.chi, slug))
	_, err = f.Sharing.PublicCopy(ctx, slug)
	wantKind(t, err, kernel.KindNotFound, "a removed page")
	wantKind(t, f.Sharing.RemovePublic(ctx, f.ana, slug), kernel.KindNotFound, "removing twice")
}

// A source switched off is not one agents can publish to: `cadenza hosts`
// says so and `cadenza share` refuses instead of leaving a request.
func TestAgentsCannotPublishToASourceSwitchedOff(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	off := false
	_, err = f.Sharing.SetHost(ctx, f.ana, h.ID, sharing.ShareHostSettings{Publishes: &off})
	must(t, err)
	hosts, err := f.Sharing.AgentHosts(ctx, f.ana)
	must(t, err)
	if len(hosts.Hosts) != 1 || hosts.Hosts[0].AgentsMayPublish {
		t.Fatalf("hosts %+v", hosts)
	}
	_, err = f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: h.Name})
	wantKind(t, err, kernel.KindForbidden, "sharing to a source switched off")
	reqs, err := f.Sharing.PublishRequests(ctx, f.ana)
	must(t, err)
	if len(reqs.Requests) != 0 {
		t.Fatalf("a request was left waiting: %+v", reqs.Requests)
	}
}
