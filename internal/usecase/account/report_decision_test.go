package account_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// takenAway simulates a change of handler between the read and the update.
type takenAway struct {
	account.Store
	change func(r account.Repo) error
}

func (s takenAway) InTx(ctx context.Context, fn func(account.Repo) error) error {
	return s.Store.InTx(ctx, func(r account.Repo) error { return fn(takenAwayRepo{r, s.change}) })
}

type takenAwayRepo struct {
	account.Repo
	change func(r account.Repo) error
}

func (r takenAwayRepo) CloseAccountReport(ctx context.Context, id string, by kernel.OwnerID, status, note string, at time.Time) (bool, error) {
	if err := r.change(r.Repo); err != nil {
		return false, err
	}
	return r.Repo.CloseAccountReport(ctx, id, by, status, note, at)
}

// A decision counts only while the report is still that admin's: one released
// or taken over since it was read stays open, and nothing is done.
func TestADecisionOnAReportTakenAwayDoesNothing(t *testing.T) {
	for name, next := range map[string]kernel.OwnerID{"released": "", "another admin's": "o_next"} {
		t.Run(name, func(t *testing.T) {
			e, admin, about, id := reported(t)
			svc := account.NewService(account.Deps{Settings: e.Store.Settings(), Clock: e.Clock, Store: takenAway{e.Store.Account(), func(r account.Repo) error {
				if err := r.ReleaseAccountReports(ctx, admin); err != nil || next == "" {
					return err
				}
				return r.ClaimAccountReport(ctx, id, next)
			}}})
			for _, action := range []string{account.ReportDismissed, account.ReportSuspended} {
				wantKind(t, svc.ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: action}), kernel.KindForbidden, action)
			}
			rep, err := e.Store.Account().GetAccountReport(ctx, id)
			must(t, err)
			if n := logged(t, e, "report-dismissed") + logged(t, e, "suspend"); rep.Status != account.ReportOpen || svc.Suspended(about) || n != 0 {
				t.Errorf("the report is %s, suspended: %v, %d lines in the log", rep.Status, svc.Suspended(about), n)
			}
		})
	}
}

// SQLite checks Done when the writer is already taken (Pools.LockWrite).
// Signal there, not before the second transaction reaches the writer.
type waitingWriter struct {
	context.Context
	queued func()
}

func signalWriterWait(ctx context.Context, asked chan struct{}) context.Context {
	return waitingWriter{ctx, sync.OnceFunc(func() { close(asked) })}
}

func (w waitingWriter) Done() <-chan struct{} {
	w.queued()
	return w.Context.Done()
}

func waitForWriter(t *testing.T, asked <-chan struct{}, done <-chan error) {
	t.Helper()
	select {
	case <-asked:
	case err := <-done:
		t.Fatalf("the second transaction ended without waiting: %v", err)
	}
}

// turns is a store that says when a transaction queues for the writer, and runs
// beforeCommit once one has made its changes.
type turns struct {
	account.Store
	asked        chan struct{}
	beforeCommit func()
}

func inTurn(e *testkit.Env, s turns) *account.Service {
	s.Store = e.Store.Account()
	return account.NewService(account.Deps{Store: s, Settings: e.Store.Settings(), Clock: e.Clock})
}

func (s turns) InTx(ctx context.Context, fn func(account.Repo) error) error {
	if s.asked != nil {
		ctx = signalWriterWait(ctx, s.asked)
	}
	return s.Store.InTx(ctx, func(r account.Repo) error {
		err := fn(r)
		if err == nil && s.beforeCommit != nil {
			s.beforeCommit()
		}
		return err
	})
}

// On SQLite a decision that comes while its admin is being made a member or
// suspended has its turn after that, and is refused.
func TestADecisionComesAfterItsAdminStopped(t *testing.T) {
	for name, stop := range map[string]func(svc *account.Service, owner, admin kernel.OwnerID) error{
		"a member": func(svc *account.Service, owner, admin kernel.OwnerID) error {
			return svc.SetRole(ctx, owner, admin, account.RoleMember)
		},
		"suspended": func(svc *account.Service, owner, admin kernel.OwnerID) error {
			return svc.Suspend(ctx, owner, admin, account.SuspendInput{Suspended: true})
		},
	} {
		t.Run(name, func(t *testing.T) {
			e, owner, about, _ := reported(t)
			admin, _ := e.Member(t, "ada@acme.dev", account.RoleAdmin)
			id := openReport(t, e, admin, about, "c_2")
			asked, decided := make(chan struct{}), make(chan error, 1)
			must(t, stop(inTurn(e, turns{beforeCommit: func() {
				go func() {
					decided <- inTurn(e, turns{asked: asked}).ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: account.ReportDismissed})
				}()
				waitForWriter(t, asked, decided)
			}}), owner, admin))
			wantKind(t, <-decided, kernel.KindForbidden, "the decision")
			if n := logged(t, e, "report-dismissed"); n != 0 {
				t.Errorf("logged %d dismissals, want none", n)
			}
			wantHandler(t, e, id, "")
			if n, err := e.Accounts.CountOpenReports(ctx); err != nil || n != 2 {
				t.Errorf("%d open reports, %v; want 2", n, err)
			}
		})
	}
}

func TestADeletedAdminLeavesTheDecisionToAnother(t *testing.T) {
	e, owner, about, _ := reported(t)
	admin, _ := e.Member(t, "ada@acme.dev", account.RoleAdmin)
	id := openReport(t, e, admin, about, "c_2")
	must(t, e.Accounts.DeleteSelf(ctx, admin, "ada@acme.dev"))
	wantHandler(t, e, id, "")
	_, err := e.Accounts.OpenReport(ctx, owner, id)
	must(t, err)
	must(t, e.Accounts.ResolveReport(ctx, owner, id, account.ReportResolveInput{Action: account.ReportDismissed}))
	wantHandler(t, e, id, owner)
}

func TestTwoAdminsDecideInTurn(t *testing.T) {
	e, owner, _, id := reported(t)
	other, _ := e.Member(t, "ada@acme.dev", account.RoleAdmin)
	asked, decided := make(chan struct{}), make(chan error, 1)
	first := inTurn(e, turns{beforeCommit: func() {
		go func() {
			decided <- inTurn(e, turns{asked: asked}).ResolveReport(ctx, other, id, account.ReportResolveInput{Action: account.ReportSuspended})
		}()
		waitForWriter(t, asked, decided)
	}})
	must(t, first.ResolveReport(ctx, owner, id, account.ReportResolveInput{Action: account.ReportDismissed}))
	wantKind(t, <-decided, kernel.KindConflict, "a different decision")
	wantHandler(t, e, id, owner)
}

func TestDemotionWaitsForTheDecision(t *testing.T) {
	e, owner, about, _ := reported(t)
	admin, _ := e.Member(t, "ada@acme.dev", account.RoleAdmin)
	id := openReport(t, e, admin, about, "c_2")
	asked, demoted := make(chan struct{}), make(chan error, 1)
	first := inTurn(e, turns{beforeCommit: func() {
		go func() {
			demoted <- inTurn(e, turns{asked: asked}).SetRole(ctx, owner, admin, account.RoleMember)
		}()
		waitForWriter(t, asked, demoted)
	}})
	answer := account.ReportResolveInput{Action: account.ReportDismissed}
	must(t, first.ResolveReport(ctx, admin, id, answer))
	must(t, <-demoted)
	a, err := e.Store.Account().GetAccount(ctx, admin)
	must(t, err)
	if a.Role != account.RoleMember {
		t.Errorf("role = %s, want member", a.Role)
	}
	rep, err := e.Store.Account().GetAccountReport(ctx, id)
	must(t, err)
	if rep.Status != account.ReportDismissed || rep.HandledBy != admin {
		t.Errorf("report is %s, handled by %q; want dismissed, %q", rep.Status, rep.HandledBy, admin)
	}
	must(t, e.Accounts.ResolveReport(ctx, owner, id, answer))
	wantHandler(t, e, id, admin)
	if n := logged(t, e, "report-dismissed"); n != 1 {
		t.Errorf("logged %d dismissals, want one", n)
	}
}
