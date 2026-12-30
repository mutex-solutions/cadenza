package sharing_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The owner finds every public link agents made, which agent on which
// computer, also once its source is gone, and none they made themselves.
func TestAgentLinksList(t *testing.T) {
	f := setup(t)
	host, svc, _ := f.publishing(t)
	_, err := svc.Publish(ctx, f.ana, f.publish(t, ""), sharing.PublishInput{HostID: host})
	must(t, err)
	_, err = svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: linkHost, Sync: true})
	must(t, err)
	must(t, svc.RemoveHost(ctx, f.ana, host))
	links, err := svc.AgentLinks(ctx, f.ana)
	must(t, err)
	if len(links.Copies) != 1 {
		t.Fatalf("links %+v", links.Copies)
	}
	c := links.Copies[0]
	if c.ArtifactID != f.artifact || c.SentBy != "Claude Code" || c.MachineID != f.agent.MachineID || c.Version != 1 || c.Sync != sharingdomain.SyncAuto {
		t.Fatalf("link %+v", c)
	}
	others, err := svc.AgentLinks(ctx, f.bao)
	must(t, err)
	if len(others.Copies) != 0 {
		t.Fatalf("another account's links: %+v", others.Copies)
	}
}

// Agents publishing is on while one source that takes links lets them.
func TestAgentPublishingFollowsTheSwitches(t *testing.T) {
	f := setup(t)
	now := func() sharing.AgentPublishing {
		t.Helper()
		p, err := f.Sharing.AgentPublishing(ctx, f.ana)
		must(t, err)
		return p
	}
	must(t, f.Sharing.RemoveHost(ctx, f.ana, f.needsHere(t).ID))
	if p := now(); p.On || p.Notice || len(p.Hosts) != 0 {
		t.Fatalf("with no source: %+v", p)
	}
	host, _, _ := f.publishing(t)
	// A source connected now says so itself: no notice.
	if p := now(); !p.On || p.Notice || len(p.Hosts) != 1 || p.Hosts[0].Name != "Team" || !p.Hosts[0].AgentsMayPublish {
		t.Fatalf("with a source: %+v", p)
	}
	off, on := false, true
	_, err := f.Sharing.SetHost(ctx, f.ana, host, sharing.ShareHostSettings{AgentsMayPublish: &off})
	must(t, err)
	if p := now(); p.On || len(p.Hosts) != 1 {
		t.Fatalf("switched off: %+v", p)
	}
	_, err = f.Sharing.SetHost(ctx, f.ana, host, sharing.ShareHostSettings{AgentsMayPublish: &on, Publishes: &off})
	must(t, err)
	if p := now(); p.On || len(p.Hosts) != 0 {
		t.Fatalf("a source that takes nothing: %+v", p)
	}
}

// What another server or a reader gets names nobody who made the version:
// not the agent, not the owner's part in it.
func TestCopiesSayNothingAboutWhoMadeThem(t *testing.T) {
	f := setup(t)
	_, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: linkHost, Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	remote := &keepingRemote{}
	svc := testService(f, f.Store.Sharing(), remote)
	_, err = svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	f.publish(t, f.artifact)
	_, err = svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	out, err := svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	_, err = svc.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	must(t, err)
	items := f.shared(t, f.bao)
	_, err = svc.Decide(ctx, f.bao, items[0].ID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	shared, err := svc.SharedCopy(ctx, f.bao, items[0].ID)
	must(t, err)
	if len(remote.got) != 2 {
		t.Fatalf("%d copies left, want a link and its update", len(remote.got))
	}
	for _, v := range []any{remote.got, items, shared} {
		raw, err := json.Marshal(v)
		must(t, err)
		for _, word := range []string{"Claude", `"author"`, `"sent_by"`, f.agent.SessionID, f.agent.MachineID} {
			if strings.Contains(string(raw), word) {
				t.Errorf("a copy says %s: %s", word, raw)
			}
		}
	}
}

// keepingRemote keeps every copy that leaves.
type keepingRemote struct {
	countingRemote
	got []sharing.IncomingCopy
}

func (r *keepingRemote) Create(_ context.Context, _ sharing.Conn, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	r.got = append(r.got, in)
	return sharing.IncomingCopyOutput{ID: kernel.NewID("c"), Link: linkHost + "/p/x", State: sharingdomain.CopyPublic}, nil
}

func (r *keepingRemote) Update(_ context.Context, _ sharing.Conn, _ string, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	r.got = append(r.got, in)
	return sharing.IncomingCopyOutput{}, nil
}
