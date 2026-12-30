package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

const reportID = "rp_1"

// openHandled is a server with an owner, the admins ada and bao, and a report
// that ada, with that role now, had opened.
func openHandled(t *testing.T, at time.Time, role string) (*Store, *account.Service) {
	t.Helper()
	s := openEmpty(t)
	r, ctx := s.Account(), t.Context()
	for id, role := range map[kernel.OwnerID]string{"o_owner": account.RoleOwner, "o_ada": role, "o_bao": account.RoleAdmin} {
		must(t, r.CreateAccount(ctx, &account.Account{ID: id, Email: string(id) + "@x.dev", Role: role, CreatedAt: at}))
	}
	must(t, r.CreateAccountReport(ctx, &account.Report{ID: reportID, AccountID: "o_other", Kind: account.ReportAccount, CreatedAt: at}))
	must(t, r.ClaimAccountReport(ctx, reportID, "o_ada"))
	return s, account.NewService(account.Deps{Store: r, Settings: s.Settings(), Clock: kernel.NewFakeClock(at)})
}

func handledBy(t *testing.T, s *Store, want kernel.OwnerID) {
	t.Helper()
	if rep, err := s.Account().GetAccountReport(t.Context(), reportID); err != nil || rep.HandledBy != want {
		t.Errorf("handled by %q, %v; want %q", rep.HandledBy, err, want)
	}
}

// Two admins open a report a former admin had left, in the same moment: the
// first has it, and the second waits and hears so.
func TestTwoAdminsTakeOverOneReport(t *testing.T) {
	at := time.UnixMilli(1_800_000_000_000)
	s, svc := openHandled(t, at, account.RoleMember)
	ctx, second := t.Context(), make(chan error, 1)
	must(t, s.Account().InTx(ctx, func(r account.Repo) error {
		if err := r.ClaimAccountReport(ctx, reportID, "o_owner"); err != nil {
			return err
		}
		go func() {
			_, err := svc.OpenReport(ctx, "o_bao", reportID)
			second <- err
		}()
		if !waitsOrEnds(ctx, t, s, second) {
			t.Error("the second admin did not wait for the first")
		}
		return nil
	}))
	if err := <-second; !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("the second admin: %v", err)
	}
	handledBy(t, s, "o_owner")
}

// An admin opens another report while they stop being one: the change waits,
// and then frees that report too.
func TestAReportOpenedWhileTheAdminStops(t *testing.T) {
	at := time.UnixMilli(1_800_000_000_000)
	for name, stop := range map[string]func(context.Context, *account.Service) error{
		"a member": func(ctx context.Context, svc *account.Service) error {
			return svc.SetRole(ctx, "o_owner", "o_ada", account.RoleMember)
		},
		"suspended": func(ctx context.Context, svc *account.Service) error {
			return svc.Suspend(ctx, "o_owner", "o_ada", account.SuspendInput{Suspended: true})
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, svc := openHandled(t, at, account.RoleAdmin)
			ctx, stopped := t.Context(), make(chan error, 1)
			must(t, s.Account().InTx(ctx, func(r account.Repo) error { // as OpenReport does
				if err := r.LockOwner(ctx, "o_ada"); err != nil {
					return err
				}
				go func() { stopped <- stop(ctx, svc) }()
				if !waitsOrEnds(ctx, t, s, stopped) {
					t.Error("the change did not wait for the report")
				}
				if err := r.CreateAccountReport(ctx, &account.Report{ID: "rp_2", AccountID: "o_other", Kind: account.ReportAccount, CreatedAt: at}); err != nil {
					return err
				}
				return r.ClaimAccountReport(ctx, "rp_2", "o_ada")
			}))
			must(t, <-stopped)
			handledBy(t, s, "")
			if rep, err := s.Account().GetAccountReport(ctx, "rp_2"); err != nil || rep.HandledBy != "" {
				t.Errorf("the report opened meanwhile is handled by %q, %v", rep.HandledBy, err)
			}
		})
	}
}
