package sharing_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// linkBarrier runs before once, right after an agent's share looked for the
// links that are there.
type linkBarrier struct {
	sharing.Store
	before func()
}

func (b *linkBarrier) ListActiveSent(ctx context.Context, o kernel.OwnerID, id string) ([]sharingdomain.Sent, error) {
	sent, err := b.Store.ListActiveSent(ctx, o, id)
	if fn := b.before; fn != nil {
		b.before = nil
		fn()
	}
	return sent, err
}

// While an agent publishes, the owner's answer about the same place waits:
// it is never taken and then ignored, and never makes a second link.
func TestAnAnswerNeverCrossesAPublish(t *testing.T) {
	for _, decision := range []string{sharingdomain.PublishDeny, sharingdomain.PublishAllow} {
		t.Run(decision, func(t *testing.T) {
			f := setup(t)
			host, _, remote := f.publishing(t)
			b := &linkBarrier{Store: f.Store.Sharing()}
			svc := testService(f, b, remote)
			flip := func(on bool) {
				_, err := svc.SetHost(ctx, f.ana, host, sharing.ShareHostSettings{AgentsMayPublish: &on})
				must(t, err)
			}
			flip(false)
			ask, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
			must(t, err)
			flip(true)
			b.before = func() {
				_, err := svc.DecidePublish(ctx, f.ana, ask.RequestID, sharing.PublishAnswer{Decision: decision, Version: 1})
				wantKind(t, err, kernel.KindConflict, "answering while the link is being made")
			}
			_, err = svc.AgentShare(ctx, f.agent, f.artifact, toHost)
			must(t, err)
			if remote.count() != 1 {
				t.Fatalf("%d links, want 1", remote.count())
			}
			reqs, err := svc.PublishRequests(ctx, f.ana)
			must(t, err)
			if len(reqs.Requests) != 0 {
				t.Fatalf("still waiting: %+v", reqs.Requests)
			}
			_, err = svc.DecidePublish(ctx, f.ana, ask.RequestID, sharing.PublishAnswer{Decision: decision, Version: 1})
			wantKind(t, err, kernel.KindConflict, "answering once the link is there")
		})
	}
}

// decidingRemote runs during once, while a copy is on its way.
type decidingRemote struct {
	countingRemote
	during func()
}

func (r *decidingRemote) Create(ctx context.Context, c sharing.Conn, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	if fn := r.during; fn != nil {
		r.during = nil
		fn()
	}
	return r.countingRemote.Create(ctx, c, in)
}

// While an allowed link is being made, an agent's own publish waits for it
// and then answers with that link.
func TestAPublishNeverCrossesAnAllow(t *testing.T) {
	f := setup(t)
	host, _, _ := f.publishing(t)
	remote := &decidingRemote{}
	svc := testService(f, f.Store.Sharing(), remote)
	off, on := false, true
	_, err := svc.SetHost(ctx, f.ana, host, sharing.ShareHostSettings{AgentsMayPublish: &off})
	must(t, err)
	ask, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	_, err = svc.SetHost(ctx, f.ana, host, sharing.ShareHostSettings{AgentsMayPublish: &on})
	must(t, err)
	remote.during = func() {
		_, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
		wantKind(t, err, kernel.KindConflict, "publishing while the allowed link is being made")
	}
	_, err = svc.DecidePublish(ctx, f.ana, ask.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
	must(t, err)
	_, err = svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	if remote.count() != 1 {
		t.Fatalf("%d links, want 1", remote.count())
	}
}

// An agent moves its link to the version it could open, not to one that came
// after it lost access.
func TestAgentsMoveALinkOnlyToWhatTheyOpened(t *testing.T) {
	f := setup(t)
	f.publishing(t)
	reader := f.reader(t)
	f.level(t, permissiondomain.LevelEverything)
	remote := &keepingRemote{}
	b := &linkBarrier{Store: f.Store.Sharing()}
	svc := testService(f, b, remote)
	_, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	f.publish(t, f.artifact)
	b.before = func() {
		f.level(t, permissiondomain.LevelOwnWork)
		f.publish(t, f.artifact)
	}
	_, err = svc.AgentShare(ctx, reader, f.artifact, toHost)
	must(t, err)
	if v := remote.got[1].Content.Version; v != 2 {
		t.Fatalf("opened version 2, published version %d", v)
	}
	copies, err := svc.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	if copies.Copies[0].Version != 2 {
		t.Fatalf("the link says version %d", copies.Copies[0].Version)
	}
}

// goneRemote is a source where the page was removed once gone is set.
type goneRemote struct {
	countingRemote
	gone bool
}

func (r *goneRemote) answer() error {
	if r.gone {
		return kernel.NotFound("copy not found")
	}
	return nil
}

func (r *goneRemote) Update(context.Context, sharing.Conn, string, sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	return sharing.IncomingCopyOutput{}, r.answer()
}

func (r *goneRemote) Remove(context.Context, sharing.Conn, string) error { return r.answer() }

// Once its page is removed where it lives, an agent shares there again with a
// new link, for the same version and for a newer one. A page that may still
// be there keeps its link listed, and the agent hears what to do.
func TestAgentsShareAgainWhenTheirPageIsGone(t *testing.T) {
	for _, c := range []struct {
		name  string
		newer bool
		state sharing.LinkState
		links int
	}{
		{"same version", false, sharing.LinkGone, 2},
		{"newer version", true, sharing.LinkGone, 2},
		{"the link may still work", true, sharing.LinkUnknown, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := setup(t)
			f.publishing(t)
			remote := &goneRemote{}
			checker := &links{}
			svc := sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: f.Files, Remote: remote,
				LinkChecker: checker, Renderer: testkit.Markdown{}, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus,
				BaseURL: f.BaseURL, AllowLoopback: true})
			_, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
			must(t, err)
			remote.gone, checker.state = true, c.state
			if c.newer {
				f.publish(t, f.artifact)
			}
			_, err = svc.AgentShare(ctx, f.agent, f.artifact, toHost)
			if c.state == sharing.LinkGone {
				must(t, err)
			} else if wantKind(t, err, kernel.KindConflict, "a page that may still be there"); !strings.Contains(kernelFix(err), "ask your human") {
				t.Fatalf("fix %q", kernelFix(err))
			}
			listed, err := svc.AgentLinks(ctx, f.ana)
			must(t, err)
			if remote.count() != c.links || len(listed.Copies) != 1 {
				t.Fatalf("%d links made, %d listed", remote.count(), len(listed.Copies))
			}
			for _, did := range f.words(t, svc, f.artifact) {
				if !strings.HasPrefix(did, "agent ") {
					t.Errorf("the owner did nothing, and the trace says %q", did)
				}
			}
		})
	}
}

// An agent that asks for Keep up to date on a link whose setting the owner
// chose hears that it stays as it is.
func TestAgentsHearThatALinkStaysAsTheOwnerSetIt(t *testing.T) {
	f := setup(t)
	_, svc, _ := f.publishing(t)
	synced := sharing.AgentShareInput{To: linkHost, Sync: true}
	first, err := svc.AgentShare(ctx, f.agent, f.artifact, synced)
	must(t, err)
	copies, err := svc.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	_, err = svc.SetSync(ctx, f.ana, copies.Copies[0].ID, false)
	must(t, err)
	kept, err := svc.AgentShare(ctx, f.agent, f.artifact, synced)
	must(t, err)
	plain, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	if first.Note != "" || plain.Note != "" || !strings.Contains(kept.Note, "not kept up to date") {
		t.Fatalf("first %q, kept %q, plain %q", first.Note, kept.Note, plain.Note)
	}
}

// noticeStore has a notice waiting until it is cleared.
type noticeStore struct {
	sharing.Store
	cleared []kernel.OwnerID
}

func (n *noticeStore) ListShareHosts(ctx context.Context, o kernel.OwnerID) ([]sharingdomain.Host, error) {
	hosts, err := n.Store.ListShareHosts(ctx, o)
	for i := range hosts {
		hosts[i].PublishNotice = len(n.cleared) == 0
	}
	return hosts, err
}

func (n *noticeStore) ClearPublishNotice(_ context.Context, o kernel.OwnerID) error {
	n.cleared = append(n.cleared, o)
	return nil
}

// OK on the notice ends it for the account that pressed it.
func TestSeeingTheNoticeEndsIt(t *testing.T) {
	f := setup(t)
	f.publishing(t)
	st := &noticeStore{Store: f.Store.Sharing()}
	svc := testService(f, st, &countingRemote{})
	for _, want := range []bool{true, false} {
		p, err := svc.AgentPublishing(ctx, f.ana)
		must(t, err)
		if p.Notice != want {
			t.Fatalf("notice %v, want %v", p.Notice, want)
		}
		must(t, svc.SeenAgentPublishing(ctx, f.ana))
	}
	if st.cleared[0] != f.ana {
		t.Fatalf("cleared for %v", st.cleared)
	}
}
