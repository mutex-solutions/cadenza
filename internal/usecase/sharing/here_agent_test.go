package sharing_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// ownHost is this server as a source of ana's, nil while it is none.
func (f *fixture) ownHost(t *testing.T) *sharing.ShareHost {
	t.Helper()
	list, err := f.Sharing.Hosts(ctx, f.ana)
	must(t, err)
	for i := range list.Hosts {
		if list.Hosts[i].Here {
			return &list.Hosts[i]
		}
	}
	return nil
}

// elsewhere are the listed sources but this server, which a Public one is from
// the start.
func elsewhere(l sharing.ShareHostList) []sharing.ShareHost {
	return slices.DeleteFunc(slices.Clone(l.Hosts), func(h sharing.ShareHost) bool { return h.Here })
}

// needsHere is ownHost where it has to be there.
func (f *fixture) needsHere(t *testing.T) *sharing.ShareHost {
	t.Helper()
	h := f.ownHost(t)
	if h == nil {
		t.Fatal("this server is not among the sources")
	}
	return h
}

func TestFirstAgentPageHereNeedsApproval(t *testing.T) {
	f := setup(t)
	hosts, err := f.Sharing.AgentHosts(ctx, f.ana)
	must(t, err)
	if len(hosts.Hosts) != 1 || hosts.Hosts[0].Name != "cadenza.test" || hosts.Hosts[0].AgentsMayPublish {
		t.Fatalf("an agent sees %+v, want this server with approval required", hosts.Hosts)
	}
	out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: hosts.Hosts[0].Name})
	must(t, err)
	if out.Status != "waiting" || out.Link != "" || out.RequestID == "" {
		t.Fatalf("before approval: %+v", out)
	}
	must(t, f.allow(t, out.RequestID, 1))
	out, err = f.Sharing.PublishRequestState(ctx, f.agent, out.RequestID)
	must(t, err)
	if out.Status != "published" || !strings.HasPrefix(out.Link, f.BaseURL+"/p/") {
		t.Fatalf("shared as %+v", out)
	}
	links, err := f.Sharing.AgentLinks(ctx, f.ana)
	must(t, err)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	if len(links.Copies) != 1 || links.Copies[0].HostID != h.ID {
		t.Fatalf("the owner sees %+v, want one page on %s", links.Copies, h.ID)
	}
}

// Sharing without `cadenza hosts` before it works too.
func TestAgentAsksHereWithoutListingHosts(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: "cadenza.test"})
	must(t, err)
	if out.Status != "waiting" || out.Link != "" || out.RequestID == "" {
		t.Fatalf("shared as %+v", out)
	}
}

func TestTheSwitchForThisServerIsThereBeforeTheFirstPage(t *testing.T) {
	f := setup(t)
	may, err := f.Sharing.AgentPublishing(ctx, f.ana)
	must(t, err)
	if may.On || may.Notice {
		t.Fatalf("the apps are told %+v", may)
	}
	id := f.needsHere(t).ID
	_, err = f.Sharing.SetHost(ctx, f.ana, id, sharing.ShareHostSettings{AgentsMayPublish: new(true)})
	must(t, err)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	if h.ID != id || !h.AgentsMayPublish {
		t.Fatal("publishing here lost the owner's setting")
	}
	off := false
	_, err = f.Sharing.SetHost(ctx, f.ana, f.needsHere(t).ID, sharing.ShareHostSettings{AgentsMayPublish: &off})
	must(t, err)
	out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: "cadenza.test"})
	must(t, err)
	if out.Status != "waiting" || out.Link != "" {
		t.Fatalf("with the switch off an agent asks, got %+v", out)
	}
}

// Who lets agents publish nowhere without asking is asked here too.
func TestAgentsAskHereWhereTheyAskElsewhere(t *testing.T) {
	f := setup(t)
	key, err := f.Sharing.AddHostKey(ctx, f.bao, "elsewhere")
	must(t, err)
	other, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{Name: "Team", URL: "https://team.test", Key: key.Key})
	must(t, err)
	// Straight from the store: asked for its sources, the service adds this server.
	hosts, err := f.Store.Sharing().ListShareHosts(ctx, f.ana)
	must(t, err)
	if len(hosts) != 1 || hosts[0].ID != other.ID {
		t.Fatalf("sources %+v, want only the other one", hosts)
	}
	hosts[0].AgentsMayPublish = false
	must(t, f.Store.Sharing().UpdateShareHost(ctx, &hosts[0]))
	if h := f.ownHost(t); h == nil || h.AgentsMayPublish {
		t.Fatalf("this server is added as %+v, want agents to ask", h)
	}
}

// Removed by its owner, this server stays removed for agents, also once the
// key it had is gone, until the owner publishes here again.
func TestThisServerStaysRemoved(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.RemoveHost(ctx, f.ana, f.needsHere(t).ID))
	refused := func(when string) {
		t.Helper()
		if h := f.ownHost(t); h != nil {
			t.Fatalf("%s: it is back: %+v", when, h)
		}
		_, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: "cadenza.test"})
		wantKind(t, err, kernel.KindNotFound, when)
	}
	refused("removed")
	keys, err := f.Sharing.HostKeys(ctx, f.ana)
	must(t, err)
	for _, k := range keys.Keys {
		must(t, f.Sharing.RemoveHostKey(ctx, f.ana, k.ID))
	}
	refused("removed with its key")
	_, err = f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	if f.ownHost(t) == nil {
		t.Fatal("publishing here again didn't bring it back")
	}
}

// Before removing was kept, only the key was left of it.
func TestThisServerRemovedEarlierStaysRemoved(t *testing.T) {
	f := setup(t)
	h := f.needsHere(t)
	must(t, f.Store.Sharing().DeleteShareHost(ctx, f.ana, h.ID))
	if h := f.ownHost(t); h != nil {
		t.Fatalf("it is back: %+v", h)
	}
}

// A server in Local mode is no place for public pages, for agents neither.
func TestLocalModeIsNoSourceForAgents(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	hosts, err := e.Sharing.AgentHosts(ctx, owner)
	must(t, err)
	if len(hosts.Hosts) != 0 {
		t.Fatalf("an agent sees %+v", hosts.Hosts)
	}
}

func TestLongAddressKeepsItsURL(t *testing.T) {
	const host = "cadenza.engineering.department.example.org"
	for _, name := range []string{host, "research." + host + "." + host} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			f.BaseURL = "https://" + name
			s := testService(f, f.Store.Sharing(), nil)
			list, err := s.AgentHosts(ctx, f.ana)
			must(t, err)
			if len(list.Hosts) != 1 || list.Hosts[0].Name != name[:40] || list.Hosts[0].URL != f.BaseURL {
				t.Fatalf("first listing: %+v, want short name and full address", list.Hosts)
			}
			keys, err := f.Store.Sharing().ListHostKeys(ctx, f.ana)
			must(t, err)
			if len(keys) != 1 || keys[0].Label != name[:min(80, len(name))] {
				t.Fatal("missing or incorrect generated key label")
			}
			h, err := s.PublishHere(ctx, f.ana)
			must(t, err)
			_, err = s.SetHost(ctx, f.ana, h.ID, sharing.ShareHostSettings{AgentsMayPublish: new(true)})
			must(t, err)
			out, err := s.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: f.BaseURL})
			must(t, err)
			if !strings.HasPrefix(out.Link, f.BaseURL+"/p/") {
				t.Fatalf("published link: %s", out.Link)
			}
		})
	}
}

func TestLongAddressRecognizesTheKeyLeftBehind(t *testing.T) {
	f := setup(t)
	name := strings.Repeat("department.", 8) + "example.org"
	f.BaseURL = "https://" + name
	s := testService(f, f.Store.Sharing(), nil)
	_, err := s.AddHostKey(ctx, f.ana, name[:80])
	must(t, err)
	list, err := s.AgentHosts(ctx, f.ana)
	must(t, err)
	if len(list.Hosts) != 0 {
		t.Fatal("listing restored a removed source")
	}
	h, err := s.PublishHere(ctx, f.ana)
	must(t, err)
	if h.URL != f.BaseURL || h.Name != name[:40] {
		t.Fatalf("restored %q at %q", h.Name, h.URL)
	}
}
