package sharing_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A host is added with a key made on it, changed, listed for the owner and
// for agents (names only), and forgotten.
func TestHostsAddSetListRemove(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://cadenza.mutex.solutions", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	if h.Name != "Mutex" || !h.AgentsMayPublish || !h.Publishes || h.Copies == nil {
		t.Fatalf("host %+v", h)
	}
	_, err = f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://x.test", Key: "nope"})
	wantKind(t, err, kernel.KindInvalid, "a key that is not a host key")
	wantFix(t, err, "Settings → Sharing", "Host keys")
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
	team := sharing.AgentHost{Name: "Team", URL: h.URL}
	if len(elsewhere(list)) != 1 || len(agents.Hosts) != 2 || !slices.Contains(agents.Hosts, team) {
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

// Settings lists every copy that can still be removed and everyone who still
// holds one, however many newer ones were removed since.
func TestSettingsFindOldActiveCopies(t *testing.T) {
	f := setup(t)
	c, host, _ := f.link(t)
	f.send(t, "@bao")
	must(t, f.Library.Delete(ctx, f.ana, f.artifact))
	f.Clock.Advance(time.Minute)
	for range 1000 {
		s := sharingdomain.NewSent(sharingdomain.Original{Owner: f.ana, ArtifactID: f.artifact, Title: "Other", Version: 1},
			sharingdomain.AudiencePublic, false, f.Clock.Now())
		s.HostID, s.RemoteID = host.ID, kernel.NewID("c")
		s.Remove(f.Clock.Now())
		must(t, f.Store.Sharing().CreateSent(ctx, s))
	}
	list, err := f.Sharing.Hosts(ctx, f.ana)
	must(t, err)
	if got := list.Hosts[0].Copies; len(got) != 1 || got[0].ID != c.ID {
		t.Fatalf("the source lists %d copies, want the active one", len(got))
	}
	people, err := f.Sharing.People(ctx, f.ana)
	must(t, err)
	if len(people.SentTo) != 1 || people.SentTo[0].Handle != "bao" {
		t.Fatalf("sent to %+v, want Bao", people.SentTo)
	}
}

func TestComposedHostName(t *testing.T) {
	f := setup(t)
	name := strings.Repeat("e\u0302\u0301", 40)
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{Name: name, URL: "https://host.example.com", Key: sharingdomain.PrefixHostKey + "k"})
	if err != nil || h.Name != strings.Repeat("ế", 40) {
		t.Fatalf("name: %q %v", h.Name, err)
	}
}
