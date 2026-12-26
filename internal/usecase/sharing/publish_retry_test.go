package sharing_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// finishCrashStore fails one finish, as a crash between carrying out an
// allowed request and recording its decision would.
type finishCrashStore struct {
	sharing.Store
	fail bool
}

func (s *finishCrashStore) InTx(ctx context.Context, fn func(sharing.Repo) error) error {
	return s.Store.InTx(ctx, func(r sharing.Repo) error {
		return fn(&finishCrashRepo{Repo: r, store: s})
	})
}

func (s *finishCrashStore) FinishPublishRequest(ctx context.Context, r *sharingdomain.PublishRequest) error {
	if err := s.maybeFail(); err != nil {
		return err
	}
	return s.Store.FinishPublishRequest(ctx, r)
}

func (s *finishCrashStore) maybeFail() error {
	if !s.fail {
		return nil
	}
	s.fail = false
	return errors.New("simulated crash before recording the decision")
}

// finishCrashRepo rejects the finish inside its transaction.
type finishCrashRepo struct {
	sharing.Repo
	store *finishCrashStore
}

func (r *finishCrashRepo) FinishPublishRequest(ctx context.Context, req *sharingdomain.PublishRequest) error {
	if err := r.store.maybeFail(); err != nil {
		return err
	}
	return r.Repo.FinishPublishRequest(ctx, req)
}

func testService(f *fixture, store sharing.Store, remote sharing.Remote) *sharing.Service {
	return sharing.NewService(sharing.Deps{
		Store: store, Artifacts: f.Library, Files: f.Files, Remote: remote, Renderer: testkit.Markdown{},
		Mailer: f.Mail, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: f.BaseURL,
		Invites: sharingdomain.InviteRules{}, AllowLoopback: true,
	})
}

// Concurrent Allow and Deny on one request: exactly one wins and the copy
// exists only when Allow did.
func TestConcurrentAllowAndDenyDecideOnce(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	start := make(chan struct{})
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, decision := range []string{sharingdomain.PublishAllow, sharingdomain.PublishDeny} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: decision, Version: 0})
		}()
	}
	close(start)
	wg.Wait()
	allowed := errs[0] == nil
	switch {
	case allowed && kernel.Is(errs[1], kernel.KindConflict):
	case !allowed && errs[0] != nil && errs[1] == nil:
	default:
		t.Fatalf("allow %v, deny %v; want one winner and one Conflict", errs[0], errs[1])
	}
	req, err := f.Store.Sharing().GetPublishRequest(ctx, f.ana, out.RequestID)
	must(t, err)
	items := f.shared(t, f.bao)
	if allowed {
		if req.Status != sharingdomain.RequestAllowed || len(items) != 1 {
			t.Fatalf("allow won: request %s, shared %d", req.Status, len(items))
		}
	} else if req.Status != sharingdomain.RequestDenied || len(items) != 0 {
		t.Fatalf("deny won: request %s, shared %d", req.Status, len(items))
	}
}

// Two concurrent Allows send or publish one copy, not two.
func TestConcurrentAllowTwiceSendsOnce(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	start := make(chan struct{})
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
		}()
	}
	close(start)
	wg.Wait()
	wins := 0
	for _, err := range errs {
		switch {
		case err == nil:
			wins++
		case kernel.Is(err, kernel.KindConflict):
		default:
			t.Fatalf("allow: %v", err)
		}
	}
	if wins != 1 {
		t.Fatalf("%d allows won, want one", wins)
	}
	if items := f.shared(t, f.bao); len(items) != 1 {
		t.Fatalf("%d copies sent, want one", len(items))
	}
}

// A crash after an allowed send carried out its copy but before recording
// the answer: retrying completes the request without sending a second copy.
func TestAllowedSendCrashRetryDoesNotDuplicate(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	store := &finishCrashStore{Store: f.Store.Sharing(), fail: true}
	svc := testService(f, store, nil)
	_, err = svc.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	if err == nil {
		t.Fatal("the simulated crash did not fail the first attempt")
	}
	if items := f.shared(t, f.bao); len(items) != 1 {
		t.Fatalf("first attempt sent %d copies, want one", len(items))
	}
	got, err := svc.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	must(t, err)
	if got.Status != sharingdomain.CopyPending {
		t.Fatalf("retry status %q", got.Status)
	}
	if items := f.shared(t, f.bao); len(items) != 1 {
		t.Fatalf("retry sent again: %d copies", len(items))
	}
	req, err := f.Store.Sharing().GetPublishRequest(ctx, f.ana, out.RequestID)
	must(t, err)
	if req.Status != sharingdomain.RequestAllowed {
		t.Fatalf("request status %q, want allowed", req.Status)
	}
}

// countingRemote records how many copies a host received.
type countingRemote struct {
	mu       sync.Mutex
	creates  int
	keepsIDs bool // a source from v0.3.5 on
}

func (r *countingRemote) Upload(context.Context, sharing.Conn, []sharing.FileSource) (bool, error) {
	return r.keepsIDs, nil
}

func (r *countingRemote) Create(context.Context, sharing.Conn, sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.creates++
	return sharing.IncomingCopyOutput{ID: "c_remote", Link: "https://host.test/p/remote", State: sharingdomain.CopyPublic}, nil
}

func (r *countingRemote) Update(context.Context, sharing.Conn, string, sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	return sharing.IncomingCopyOutput{}, nil
}

func (r *countingRemote) Remove(context.Context, sharing.Conn, string) error { return nil }

func (r *countingRemote) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.creates
}

// Crash after an allowed publish reached the host but before recording the
// answer: retrying does not publish a second copy.
func TestAllowedPublishCrashRetryDoesNotDuplicate(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://host.test", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	req := &sharingdomain.PublishRequest{ID: kernel.NewID("pr"), Owner: f.ana, SessionID: f.agent.SessionID,
		MachineID: f.agent.MachineID, Agent: f.agent.Agent, ArtifactID: f.artifact, Dest: sharingdomain.DestHost,
		HostID: h.ID, Version: 1, Status: sharingdomain.RequestOpen, CreatedAt: f.Clock.Now()}
	must(t, f.Store.Sharing().CreatePublishRequest(ctx, req))
	store := &finishCrashStore{Store: f.Store.Sharing(), fail: true}
	remote := &countingRemote{}
	svc := testService(f, store, remote)
	_, err = svc.DecidePublish(ctx, f.ana, req.ID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	if err == nil {
		t.Fatal("the simulated crash did not fail the first attempt")
	}
	if remote.count() != 1 {
		t.Fatalf("first attempt published %d copies, want one", remote.count())
	}
	got, err := svc.DecidePublish(ctx, f.ana, req.ID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	must(t, err)
	if got.Status != sharingdomain.SharePublished || got.Link != "https://host.test/p/remote" {
		t.Fatalf("retry output %+v", got)
	}
	if remote.count() != 1 {
		t.Fatalf("retry published again: %d copies", remote.count())
	}
	done, err := f.Store.Sharing().GetPublishRequest(ctx, f.ana, req.ID)
	must(t, err)
	if done.Status != sharingdomain.RequestAllowed {
		t.Fatalf("request status %q, want allowed", done.Status)
	}
}
