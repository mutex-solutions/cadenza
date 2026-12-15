package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A host is added with a key made on it, changed, listed for the owner and
// for agents (names only), and forgotten (R25, R29).
func TestHostsAddSetListRemove(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://cadenza.mutex.solutions", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	if h.Name != "Mutex" || !h.AgentsMayPublish || !h.Publishes || h.Copies == nil {
		t.Fatalf("host %+v", h)
	}
	_, err = f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://x.test", Key: "nope"})
	wantKind(t, err, kernel.KindInvalid, "a key that is not a host key")
	off, name := false, "Team"
	h, err = f.Sharing.SetHost(ctx, f.ana, h.ID, sharing.ShareHostSettings{Name: &name, AgentsMayPublish: &off})
	must(t, err)
	if h.Name != "Team" || h.AgentsMayPublish {
		t.Fatalf("set %+v", h)
	}
	_, err = f.Sharing.SetHost(ctx, f.bao, h.ID, sharing.ShareHostSettings{Name: &name})
	wantKind(t, err, kernel.KindNotFound, "another account's host")
	list, err := f.Sharing.Hosts(ctx, f.ana)
	must(t, err)
	agents, err := f.Sharing.AgentHosts(ctx, f.ana)
	must(t, err)
	if len(list.Hosts) != 1 || len(agents.Hosts) != 1 || agents.Hosts[0].Name != "Team" || agents.Hosts[0].AgentsMayPublish {
		t.Fatalf("lists %+v %+v", list, agents)
	}
	must(t, f.Sharing.RemoveHost(ctx, f.ana, h.ID))
	wantKind(t, f.Sharing.RemoveHost(ctx, f.ana, h.ID), kernel.KindNotFound, "removing twice")
}

// Publishing to a host this server doesn't publish to is refused before
// anything leaves.
func TestPublishNeedsAPublishingHost(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "http://127.0.0.1:1", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	off := false
	_, err = f.Sharing.SetHost(ctx, f.ana, h.ID, sharing.ShareHostSettings{Publishes: &off})
	must(t, err)
	_, err = f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	wantKind(t, err, kernel.KindForbidden, "a host this server doesn't publish to")
	_, err = f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: "h_missing"})
	wantKind(t, err, kernel.KindNotFound, "a missing host")
}
