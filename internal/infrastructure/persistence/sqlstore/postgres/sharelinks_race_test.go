package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// heldAccept runs during inside an accept, after the person's row is written
// and before it is stored.
type heldAccept struct {
	sharing.Store
	during func()
}

func (h heldAccept) InTx(c context.Context, fn func(sharing.Repo) error) error {
	return h.Store.InTx(c, func(r sharing.Repo) error { return fn(heldAcceptRepo{r, h.during}) })
}

type heldAcceptRepo struct {
	sharing.Repo
	during func()
}

func (h heldAcceptRepo) AcceptShareLink(c context.Context, l *sharingdomain.ShareLink, who kernel.OwnerID, role string, at time.Time) (bool, error) {
	in, err := h.Repo.AcceptShareLink(c, l, who, role, at)
	if err == nil {
		h.during()
	}
	return in, err
}

// What shuts a link or an artifact waits for somebody who is being let in, so
// nobody is in after a delete, a block or a removal that was answered.
func TestWhatEndsALinkWaitsForAnAccept(t *testing.T) {
	const ana, eve = kernel.OwnerID("o_ana"), kernel.OwnerID("o_eve")
	at := time.UnixMilli(1_800_000_000_000)
	ctx := context.Background()
	for name, end := range map[string]func(s *Store, svc *sharing.Service, id, link string) error{
		"deleting the artifact": func(s *Store, _ *sharing.Service, id, _ string) error {
			return library.NewService(library.Deps{Store: s.Library(), Clock: kernel.NewFakeClock(at), Publisher: eventlog.NewBus(0)}).Delete(ctx, ana, id)
		},
		"deleting the link": func(_ *Store, svc *sharing.Service, _, link string) error { return svc.DeleteShareLink(ctx, ana, link) },
		"the owner blocks them": func(_ *Store, svc *sharing.Service, _, _ string) error {
			return svc.Block(ctx, ana, string(eve), true)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := openEmpty(t) //nolint:contextcheck // the test's own context
			for _, id := range []kernel.OwnerID{ana, eve} {
				must(t, s.Account().CreateAccount(ctx, &account.Account{ID: id, Email: string(id[2:]) + "@example.com", Role: account.RoleMember, CreatedAt: at}))
			}
			th := library.NewThread(library.Actor{Owner: ana, SessionID: "s_1", MachineID: "m_1"}, "Plan", at)
			must(t, s.Library().CreateThread(ctx, th))
			svc := storetest.SharingOver(t, s, s.Sharing())
			l, err := svc.MakeShareLink(ctx, ana, th.ID, sharing.ShareLinkInput{Role: librarydomain.RoleView, SendID: "press-0001"})
			must(t, err)
			ended := make(chan error, 1)
			early := false
			during := func() {
				go func() { ended <- end(s, svc, th.ID, l.ID) }()
				for range 1000 {
					var n int
					must(t, s.p.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n))
					if n > 0 {
						return
					}
					select {
					case err := <-ended:
						early = true
						ended <- err
						return
					case <-time.After(5 * time.Millisecond):
					}
				}
				t.Error("it neither ended nor waited")
			}
			_, err = storetest.SharingOver(t, s, heldAccept{s.Sharing(), during}).AcceptShareLink(ctx, eve, l.Address, "")
			must(t, err)
			must(t, <-ended)
			if early {
				t.Error("it was done while the accept was still being stored: the person comes in after it")
			}
			_, err = library.NewService(library.Deps{Store: s.Library(), Clock: kernel.NewFakeClock(at)}).
				Resolve(ctx, library.Caller{Account: eve}, th.ID, librarydomain.RoleView)
			if in := err == nil; in != (name == "deleting the link") {
				t.Errorf("Eve is in: %v (%v)", in, err)
			}
			if _, err := svc.AcceptShareLink(ctx, eve, l.Address, ""); !kernel.Is(err, kernel.KindNotFound) {
				t.Errorf("the link afterwards: %v", err)
			}
		})
	}
}
