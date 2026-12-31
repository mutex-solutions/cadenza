package storetest

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// pausedSharing runs replacing right before a host is replaced, and refused
// once a refusal is stored but not committed.
type pausedSharing struct {
	sharing.Store
	replacing, refused func()
}

type pausedSharingRepo struct {
	sharing.Repo
	at *pausedSharing
}

func (p *pausedSharing) InTx(ctx context.Context, fn func(sharing.Repo) error) error {
	return p.Store.InTx(ctx, func(r sharing.Repo) error { return fn(pausedSharingRepo{r, p}) })
}

func (r pausedSharingRepo) ReplaceShareHost(ctx context.Context, old string, h *sharingdomain.Host) error {
	r.at.replacing()
	return r.Repo.ReplaceShareHost(ctx, old, h)
}

func (r pausedSharingRepo) UpdatePublishRequest(ctx context.Context, req *sharingdomain.PublishRequest) error {
	if err := r.Repo.UpdatePublishRequest(ctx, req); err != nil {
		return err
	}
	r.at.refused()
	return nil
}

func testRefusalOrder(t *testing.T, s Store) { RefusalOrder(t, s, func() {}) }

// RefusalOrder starts an owner's no inside the change of its host's key, and
// the change inside the no. Whichever commits first, a no that was taken counts
// on the host from then on, and one that came too late is refused. wait returns
// once a transaction waits for a lock.
func RefusalOrder(t *testing.T, s Store, wait func()) {
	for _, name := range []string{"a page", "a person"} {
		t.Run(name+", the key first", func(t *testing.T) {
			x := newRefusal(t, s, name == "a person")
			denied := make(chan error, 1)
			next, err := x.change(&pausedSharing{Store: s.Sharing(), replacing: func() {
				go func() { denied <- x.deny(s.Sharing()) }()
				wait()
			}})
			must(t, err)
			if err := <-denied; !kernel.Is(err, kernel.KindConflict) {
				t.Errorf("the late no: %v, want a conflict", err)
			}
			x.wantRefused(t, next.ID, 0)
		})
		t.Run(name+", the no first", func(t *testing.T) {
			x := newRefusal(t, s, name == "a person")
			type changed struct {
				host sharing.ShareHost
				err  error
			}
			done := make(chan changed, 1)
			must(t, x.deny(&pausedSharing{Store: s.Sharing(), refused: func() {
				go func() {
					h, err := x.change(s.Sharing())
					done <- changed{h, err}
				}()
				wait()
			}}))
			next := <-done
			must(t, next.err)
			x.wantRefused(t, next.host.ID, 1)
		})
	}
}

// refusal is an agent's request that waits for the owner, for a host.
type refusal struct {
	s         Store
	host, req string
}

func refusalService(s Store, st sharing.Store) *sharing.Service {
	return shareWith(sharingOnly{s, st}, publicServer{})
}

// sharingOnly is a store with another one for sharing.
type sharingOnly struct {
	Store
	sharing sharing.Store
}

func (s sharingOnly) Sharing() sharing.Store { return s.sharing }

func newRefusal(t *testing.T, s Store, person bool) refusal {
	t.Helper()
	id := kernel.NewID("h") // other tests leave hosts too
	h, err := sharingdomain.NewHost(owner, id, "https://"+strings.ReplaceAll(id, "_", "-")+".example.com", sharingdomain.PrefixHostKey+kernel.NewID("k"), t0, false)
	must(t, err)
	h.AgentsMayPublish = false
	must(t, s.Sharing().CreateShareHost(ctx, h))
	w := newAgentWork(t, s, "Plan", false)
	in := sharing.AgentShareInput{To: h.ID}
	if person {
		in = sharing.AgentShareInput{ToPerson: "@bao", Host: h.ID}
	}
	out, err := refusalService(s, s.Sharing()).AgentShare(ctx, w.a, w.thread, in)
	must(t, err)
	return refusal{s, h.ID, out.RequestID}
}

func (x refusal) change(st sharing.Store) (sharing.ShareHost, error) {
	return refusalService(x.s, st).SetHost(ctx, owner, x.host, sharing.ShareHostSettings{Key: new(sharingdomain.PrefixHostKey + kernel.NewID("k"))})
}

func (x refusal) deny(st sharing.Store) error {
	_, err := refusalService(x.s, st).DecidePublish(ctx, owner, x.req, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny})
	return err
}

func (x refusal) wantRefused(t *testing.T, host string, want int) {
	t.Helper()
	refused, err := x.s.Sharing().ListRefusedOnHost(ctx, owner, host)
	must(t, err)
	req, err := x.s.Sharing().GetPublishRequest(ctx, owner, x.req)
	must(t, err)
	if len(refused) != want || req.Waiting() {
		t.Errorf("%d refusals on the host, want %d; the request is %s", len(refused), want, req.Status)
	}
}
