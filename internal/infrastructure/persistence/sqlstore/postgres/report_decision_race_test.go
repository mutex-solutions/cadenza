package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// pausing is an account store that runs beforeClose right before a report is
// closed, and beforeCommit once a transaction has made its changes.
type pausing struct {
	account.Store
	beforeClose, beforeCommit func()
}

func (p pausing) InTx(ctx context.Context, fn func(account.Repo) error) error {
	return p.Store.InTx(ctx, func(r account.Repo) error {
		err := fn(pausingRepo{r, p.beforeClose})
		if err == nil && p.beforeCommit != nil {
			p.beforeCommit()
		}
		return err
	})
}

type pausingRepo struct {
	account.Repo
	beforeClose func()
}

func (r pausingRepo) CloseAccountReport(ctx context.Context, id string, by kernel.OwnerID, status, note string, at time.Time) (bool, error) {
	if r.beforeClose != nil {
		r.beforeClose()
	}
	return r.Repo.CloseAccountReport(ctx, id, by, status, note, at)
}

func pausingService(s *Store, at time.Time, p pausing) *account.Service {
	p.Store = s.Account()
	return account.NewService(account.Deps{Store: p, Settings: s.Settings(), Clock: kernel.NewFakeClock(at)})
}

func decide(ctx context.Context, svc *account.Service, admin kernel.OwnerID, action string) error {
	return svc.ResolveReport(ctx, admin, reportID, account.ReportResolveInput{Action: action})
}

// Each case calls during after releasing the report but before commit,
// passing the number of transactions already waiting for a lock.
var adaStops = map[string]func(ctx context.Context, t *testing.T, s *Store, at time.Time, during func(waiting int)) error{
	"a member": func(ctx context.Context, _ *testing.T, s *Store, at time.Time, during func(int)) error {
		return pausingService(s, at, pausing{beforeCommit: func() { during(0) }}).SetRole(ctx, "o_owner", "o_ada", account.RoleMember)
	},
	"suspended": func(ctx context.Context, _ *testing.T, s *Store, at time.Time, during func(int)) error {
		return pausingService(s, at, pausing{beforeCommit: func() { during(0) }}).Suspend(ctx, "o_owner", "o_ada", account.SuspendInput{Suspended: true})
	},
	"deleted": func(ctx context.Context, t *testing.T, s *Store, at time.Time, during func(int)) error {
		// The deletion stops where it ends the address's sign-ins.
		hold, done, err := s.p.Begin(ctx)
		must(t, err)
		defer done()
		_, err = hold.ExecContext(ctx, "LOCK TABLE email_codes IN SHARE MODE")
		must(t, err)
		deleted := make(chan error, 1)
		go func() { deleted <- deleteAda(ctx, s, at) }()
		if !waitsOrEnds(ctx, t, s, deleted) {
			t.Fatalf("the deletion didn't wait: %v", <-deleted)
		}
		during(1)
		must(t, hold.Rollback())
		return <-deleted
	},
}

func deleteAda(ctx context.Context, s *Store, at time.Time) error {
	_, err := s.Archive().DeleteAccount(ctx, account.Deletion{Owner: "o_ada", Email: "o_ada@x.dev", Role: account.RoleAdmin, Actor: "o_ada",
		Log: account.Action{ID: kernel.NewID("al"), At: at}})
	return err
}

func wantReport(t *testing.T, s *Store, status string, by kernel.OwnerID) {
	t.Helper()
	if rep, err := s.Account().GetAccountReport(t.Context(), reportID); err != nil || rep.Status != status || rep.HandledBy != by {
		t.Errorf("the report is %s, handled by %q, %v; want %s, %q", rep.Status, rep.HandledBy, err, status, by)
	}
}

// An admin decides a report in the moment they stop being one: the decision
// waits, is refused, and leaves the report to the other admins.
func TestADecisionWhileItsAdminStops(t *testing.T) {
	at := time.UnixMilli(1_800_000_000_000)
	for name, stop := range adaStops {
		t.Run(name, func(t *testing.T) {
			s, svc := openHandled(t, at, account.RoleAdmin)
			ctx, decided := t.Context(), make(chan error, 1)
			must(t, stop(ctx, t, s, at, func(waiting int) {
				go func() { decided <- decide(ctx, svc, "o_ada", account.ReportDismissed) }()
				if !alsoWaitsOrEnds(ctx, t, s, waiting, decided) {
					t.Error("the decision did not wait for the change")
				}
			}))
			if err := <-decided; !kernel.Is(err, kernel.KindForbidden) {
				t.Errorf("the decision: %v", err)
			}
			wantReport(t, s, account.ReportOpen, "")
			_, err := svc.OpenReport(ctx, "o_bao", reportID)
			must(t, err)
			must(t, decide(ctx, svc, "o_bao", account.ReportDismissed))
			wantReport(t, s, account.ReportDismissed, "o_bao")
		})
	}
}

// The other way round: a decision that came first stands, and stays that
// admin's.
func TestAnAdminStopsWhileTheirDecisionIsStored(t *testing.T) {
	at := time.UnixMilli(1_800_000_000_000)
	for name, stop := range map[string]func(ctx context.Context, s *Store, svc *account.Service) error{
		"a member": func(ctx context.Context, _ *Store, svc *account.Service) error {
			return svc.SetRole(ctx, "o_owner", "o_ada", account.RoleMember)
		},
		"suspended": func(ctx context.Context, _ *Store, svc *account.Service) error {
			return svc.Suspend(ctx, "o_owner", "o_ada", account.SuspendInput{Suspended: true})
		},
		"deleted": func(ctx context.Context, s *Store, _ *account.Service) error { return deleteAda(ctx, s, at) },
	} {
		t.Run(name, func(t *testing.T) {
			s, svc := openHandled(t, at, account.RoleAdmin)
			ctx, stopped := t.Context(), make(chan error, 1)
			must(t, decide(ctx, pausingService(s, at, pausing{beforeCommit: func() {
				go func() { stopped <- stop(ctx, s, svc) }()
				if !waitsOrEnds(ctx, t, s, stopped) {
					t.Error("the change did not wait for the decision")
				}
			}}), "o_ada", account.ReportDismissed))
			must(t, <-stopped)
			wantReport(t, s, account.ReportDismissed, "o_ada")
		})
	}
}

// Pause Ada between the read and the update while Bao takes over.
func TestTwoAdminsDecideOneReport(t *testing.T) {
	at := time.UnixMilli(1_800_000_000_000)
	for name, c := range map[string]struct {
		opensOnly bool
		ada       string
		want      kernel.Kind
		status    string
	}{
		"the other opened it":           {true, account.ReportDismissed, kernel.KindForbidden, account.ReportOpen},
		"the other decided differently": {false, account.ReportSuspended, kernel.KindConflict, account.ReportDismissed},
		"the other decided the same":    {false, account.ReportDismissed, "", account.ReportDismissed},
	} {
		t.Run(name, func(t *testing.T) {
			s, svc := openHandled(t, at, account.RoleAdmin)
			ctx := t.Context()
			ada := pausingService(s, at, pausing{beforeClose: func() {
				must(t, svc.SetRole(ctx, "o_owner", "o_ada", account.RoleMember))
				_, err := svc.OpenReport(ctx, "o_bao", reportID)
				must(t, err)
				if !c.opensOnly {
					must(t, decide(ctx, svc, "o_bao", account.ReportDismissed))
				}
			}})
			if err := decide(ctx, ada, "o_ada", c.ada); c.want == "" && err != nil || c.want != "" && !kernel.Is(err, c.want) {
				t.Errorf("the first decision: %v; want %q", err, c.want)
			}
			wantReport(t, s, c.status, "o_bao")
		})
	}
}
