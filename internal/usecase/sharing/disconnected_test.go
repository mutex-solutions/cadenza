package sharing_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// sources stands in for the Public sources a server is connected to: each
// key in off was disconnected there.
type sources struct {
	off   map[string]bool
	asked int      // calls that sent nothing
	sent  []string // the key of each copy that arrived
}

func (s *sources) answer(c sharing.Conn) error {
	if s.off[c.Key] {
		return &sharing.KeyRefused{Err: kernel.Forbidden("disconnected there")}
	}
	return nil
}

func (s *sources) Upload(_ context.Context, c sharing.Conn, files []sharing.FileSource) (bool, error) {
	err := s.answer(c)
	if len(files) == 0 {
		s.asked++
		if err == nil {
			// A real source checks the key first, then refuses an empty list.
			err = kernel.Invalid("send 1 to 100 files, got 0")
		}
	}
	return false, err
}

func (s *sources) Create(_ context.Context, c sharing.Conn, _ sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	if err := s.answer(c); err != nil {
		return sharing.IncomingCopyOutput{}, err
	}
	s.sent = append(s.sent, c.Key)
	return sharing.IncomingCopyOutput{ID: kernel.NewID("c"), Link: c.URL + "/s/x", State: sharingdomain.CopySent}, nil
}

func (s *sources) Update(_ context.Context, c sharing.Conn, _ string, _ sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	return sharing.IncomingCopyOutput{}, s.answer(c)
}

func (s *sources) Remove(_ context.Context, c sharing.Conn, _ string) error { return s.answer(c) }

const teamURL = "https://team.test"

// local is one person's server in Local mode, reaching src, with an artifact
// its agent made.
func local(t *testing.T, src *sources) (*fixture, *sharing.Service) {
	t.Helper()
	f := oneOwner(t)
	_, err := f.Accounts.SetMode(ctx, f.ana, account.ModeLocal)
	must(t, err)
	return f, sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: f.Files, Remote: src,
		Renderer: testkit.Markdown{}, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: f.BaseURL})
}

// oneOwner is a Public server with one account, which has no handle.
func oneOwner(t *testing.T) *fixture {
	t.Helper()
	t.Parallel()
	e := testkit.New(t)
	ana, _ := e.Public(t)
	f := &fixture{Env: e, ana: ana}
	_, f.agent = e.Session(t, e.Machine(t, "vm"), "session-1")
	f.file = e.UploadAs(t, f.agent, "a.png", media.TypePNG, []byte("pixels"))
	f.artifact = f.publish(t, "")
	return f
}

func connect(t *testing.T, svc *sharing.Service, owner kernel.OwnerID, name, url, key string) sharing.ShareHost {
	t.Helper()
	h, err := svc.AddHost(ctx, owner, sharing.ShareHostInput{Name: name, URL: url, Key: sharingdomain.PrefixHostKey + key})
	must(t, err)
	return h
}

// A source connected again after it disconnected this server lists its old
// entry last and marked, and agents get the live one.
func TestSourceConnectedAgainListsTheDeadOneLast(t *testing.T) {
	src := &sources{off: map[string]bool{sharingdomain.PrefixHostKey + "old": true}}
	f, svc := local(t, src)
	old := connect(t, svc, f.ana, "Team", teamURL, "old")
	f.Clock.Advance(1)
	again := connect(t, svc, f.ana, "Team", teamURL, "new")

	list, err := svc.Hosts(ctx, f.ana)
	must(t, err)
	if len(list.Hosts) != 2 || list.Hosts[0].ID != again.ID || list.Hosts[0].Disconnected || list.Hosts[1].ID != old.ID || !list.Hosts[1].Disconnected {
		t.Fatalf("hosts %+v", list.Hosts)
	}
	agents, err := svc.AgentHosts(ctx, f.ana)
	must(t, err)
	if len(agents.Hosts) != 1 || src.asked != 2 {
		t.Fatalf("agents see %+v after %d questions, want one source and one question each", agents.Hosts, src.asked)
	}
	out, err := svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: "Team"})
	must(t, err)
	if out.Status != sharingdomain.SharePublished || len(src.sent) != 1 || src.sent[0] != sharingdomain.PrefixHostKey+"new" {
		t.Fatalf("shared %+v with %v", out, src.sent)
	}
}

// Two accounts on one source are two entries, both working.
func TestTwoAccountsOnOneSourceStayApart(t *testing.T) {
	f, svc := local(t, &sources{})
	connect(t, svc, f.ana, "Team", teamURL, "mine")
	connect(t, svc, f.ana, "Team", teamURL, "work")
	list, err := svc.Hosts(ctx, f.ana)
	must(t, err)
	if len(list.Hosts) != 2 || list.Hosts[0].Disconnected || list.Hosts[1].Disconnected {
		t.Fatalf("hosts %+v", list.Hosts)
	}
	// Their names are the same, so the choice an agent gets is by id.
	_, err = svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@mai"})
	wantKind(t, err, kernel.KindInvalid, "two sources to choose from")
	for _, h := range list.Hosts {
		if !strings.Contains(kernelFix(err), h.ID) {
			t.Fatalf("fix %q does not name %s", kernelFix(err), h.ID)
		}
	}
}

// Any refused call marks a source, one that works clears the mark, and a
// source that is only alone is never asked for the list.
func TestUseTellsWhetherASourceIsConnected(t *testing.T) {
	key := sharingdomain.PrefixHostKey + "k"
	src := &sources{off: map[string]bool{}}
	f, svc := local(t, src)
	h := connect(t, svc, f.ana, "Team", teamURL, "k")
	disconnected := func() bool {
		t.Helper()
		list, err := svc.Hosts(ctx, f.ana)
		must(t, err)
		return list.Hosts[0].Disconnected
	}
	_, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	if disconnected() {
		t.Fatal("a source that works is marked")
	}
	src.off[key] = true
	if _, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID}); err == nil || !disconnected() {
		t.Fatalf("a source that refused is not marked: %v", err)
	}
	_, err = svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: "Team"})
	wantKind(t, err, kernel.KindForbidden, "sharing to a disconnected source")
	delete(src.off, key)
	_, err = svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	if disconnected() || src.asked != 0 {
		t.Fatalf("still marked, or asked %d times", src.asked)
	}
}

// In Local mode an agent's send goes through the one connected source; with
// none, or several, it is refused before the owner is asked.
func TestAgentSendsFromALocalServer(t *testing.T) {
	src := &sources{off: map[string]bool{}}
	f, svc := local(t, src)
	send := func() (sharing.AgentShareOutput, error) {
		return svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@mai"})
	}
	waiting := func(want int) {
		t.Helper()
		reqs, err := svc.PublishRequests(ctx, f.ana)
		must(t, err)
		if len(reqs.Requests) != want {
			t.Fatalf("requests %+v, want %d", reqs.Requests, want)
		}
	}
	_, err := send()
	wantKind(t, err, kernel.KindConflict, "nothing connected")
	if fix := kernelFix(err); !strings.HasPrefix(fix, "ask your human to connect a Public source") {
		t.Fatalf("an agent can't do this fix itself: %q", fix)
	}
	waiting(0)

	team := connect(t, svc, f.ana, "Team", teamURL, "team")
	out, err := send()
	must(t, err)
	waiting(1)
	_, err = svc.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	must(t, err)
	copies, err := svc.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	if len(src.sent) != 1 || len(copies.Copies) != 1 || copies.Copies[0].HostID != team.ID {
		t.Fatalf("sent %v, copies %+v", src.sent, copies.Copies)
	}

	connect(t, svc, f.ana, "Acme", "https://acme.test", "acme")
	_, err = send()
	wantKind(t, err, kernel.KindInvalid, "two sources to choose from")
	if fix := kernelFix(err); !strings.Contains(fix, "--host") || !strings.Contains(fix, `"Team"`) || !strings.Contains(fix, `"Acme"`) {
		t.Fatalf("fix %q", fix)
	}
	waiting(0)
}

// An agent may ask for a send before its owner chose a handle: nothing goes
// live until the owner answers.
func TestAnAgentsAskMakesNoHandleLive(t *testing.T) {
	f := oneOwner(t)
	_, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "bao@example.com"})
	must(t, err)
	reqs, err := f.Sharing.PublishRequests(ctx, f.ana)
	must(t, err)
	p, err := f.Sharing.People(ctx, f.ana)
	must(t, err)
	if len(reqs.Requests) != 1 || p.Handle != "" || p.Suggested == "" {
		t.Fatalf("requests %+v, names %+v", reqs.Requests, p.Names)
	}
}
