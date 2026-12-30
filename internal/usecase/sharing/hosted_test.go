package sharing_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// CADENZA_HOSTED=off: the server itself stays away from Cadenza Hosted.

const hostedURL = "https://cadenza.mutex.solutions"

// wire counts what would have left for another server. Only a removal may.
type wire struct {
	t       *testing.T
	api     string
	asked   int
	removed int
}

func (w *wire) Upload(context.Context, sharing.Conn, []sharing.FileSource) (bool, error) {
	w.t.Error("files left for Cadenza Hosted")
	return false, nil
}

func (w *wire) Create(context.Context, sharing.Conn, sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	w.t.Error("a copy left for Cadenza Hosted")
	return sharing.IncomingCopyOutput{}, nil
}

func (w *wire) Update(context.Context, sharing.Conn, string, sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	w.t.Error("an update left for Cadenza Hosted")
	return sharing.IncomingCopyOutput{}, nil
}

func (w *wire) Remove(context.Context, sharing.Conn, string) error {
	w.removed++
	return nil
}

func (w *wire) ResolveAPI(_ context.Context, web string) (string, error) {
	if w.api != "" {
		return w.api, nil
	}
	return web, nil
}

func (w *wire) RequestConnection(context.Context, string, string) (sharing.ConnectionRequestOutput, error) {
	w.asked++
	return sharing.ConnectionRequestOutput{ID: "cr_1", Code: "ABCD-EFGH", Secret: "s", ConfirmURL: "https://other.example/connect"}, nil
}

func (w *wire) PollConnection(context.Context, string, string, string) (sharing.ConnectionPollOutput, error) {
	return sharing.ConnectionPollOutput{Status: sharing.ConnPending}, nil
}

// hostedOff is the fixture's server again, over the same storage, with
// Cadenza Hosted turned off.
func hostedOff(t *testing.T, f *fixture) (*sharing.Service, *wire) {
	t.Helper()
	w := &wire{t: t}
	return sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: f.Files, Remote: w, Connector: w,
		Renderer: testkit.Markdown{}, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: f.BaseURL,
		AllowLoopback: true, HostedOff: true}), w
}

func TestHostedOffRefusesConnecting(t *testing.T) {
	f := setup(t)
	off, w := hostedOff(t, f)
	for _, addr := range []string{"cadenza.mutex.solutions", hostedURL + "/", "https://CADENZA.mutex.solutions:443", " " + hostedURL + "/settings "} {
		_, err := off.StartConnection(ctx, f.ana, addr, "Home")
		wantKind(t, err, kernel.KindForbidden, "connecting to "+addr)
	}
	// Another address that turns out to be Cadenza Hosted's API is refused too.
	w.api = hostedURL
	_, err := off.StartConnection(ctx, f.ana, "https://alias.example", "Home")
	wantKind(t, err, kernel.KindForbidden, "an address that resolves to Cadenza Hosted")
	if w.asked != 0 {
		t.Fatalf("asked Cadenza Hosted %d times", w.asked)
	}
	_, err = off.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: hostedURL, Key: sharingdomain.PrefixHostKey + "k"})
	wantKind(t, err, kernel.KindForbidden, "adding Cadenza Hosted with a key")

	// Other Public sources still connect, and Hosted connects when it is on.
	w.api = ""
	st, err := off.StartConnection(ctx, f.ana, "https://other.example", "Home")
	must(t, err)
	if st.Code == "" || w.asked != 1 {
		t.Fatalf("another source: %+v, asked %d", st, w.asked)
	}
	_, err = off.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://mutex.solutions", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	_, err = f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: hostedURL, Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
}

// A host connected before the switch stays listed, but nothing new goes to
// it: no publish, send, agent share or sync. Its copies can be removed.
func TestHostedOffStopsPublishingAndSync(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{Name: "Cadenza Hosted", URL: hostedURL, Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	sent := sharingdomain.NewSent(sharingdomain.Original{Owner: f.ana, ArtifactID: f.artifact, Title: "Plan", Version: 1},
		sharingdomain.AudiencePublic, true, f.Clock.Now())
	sent.HostID, sent.RemoteID, sent.Link = h.ID, "c_remote", hostedURL+"/p/x"
	must(t, f.Store.Sharing().CreateSent(ctx, sent))
	f.publish(t, f.artifact)

	off, w := hostedOff(t, f)
	_, err = off.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	wantKind(t, err, kernel.KindForbidden, "publishing")
	_, err = off.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao", HostID: h.ID})
	wantKind(t, err, kernel.KindForbidden, "sending through it")
	_, err = off.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: "Cadenza Hosted"})
	wantKind(t, err, kernel.KindForbidden, "an agent publishing")
	_, err = off.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao", Host: "Cadenza Hosted"})
	wantKind(t, err, kernel.KindForbidden, "an agent sending through it")
	reqs, err := off.PublishRequests(ctx, f.ana)
	must(t, err)
	if len(reqs.Requests) != 0 {
		t.Fatalf("requests waiting for Cadenza Hosted: %+v", reqs.Requests)
	}
	_, err = off.UpdateCopy(ctx, f.ana, sent.ID)
	wantKind(t, err, kernel.KindForbidden, "updating a copy")
	n, err := off.SyncDue(ctx)
	must(t, err)
	if n != 0 {
		t.Fatalf("synced %d copies", n)
	}
	list, err := off.Hosts(ctx, f.ana)
	must(t, err)
	if hosts := elsewhere(list); len(hosts) != 1 || len(hosts[0].Copies) != 1 || hosts[0].Copies[0].Version != 1 {
		t.Fatalf("hosts %+v", list.Hosts)
	}
	must(t, off.RemoveCopy(ctx, f.ana, sent.ID))
	if w.removed != 1 {
		t.Fatalf("removed %d times on the host", w.removed)
	}
}

func TestConnectionChecksTheAPIAddressBeforeAsking(t *testing.T) {
	f := setup(t)
	home, w := hostedOff(t, f)
	w.api = "http://other.example"
	_, err := home.StartConnection(ctx, f.ana, "https://other.example", "Home")
	if !kernel.Is(err, kernel.KindInvalid) || w.asked != 0 {
		t.Fatalf("requests = %d, error = %v", w.asked, err)
	}
}
