package postgres

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// A second tab opens a claimed report while the first tab's log entry is
// still in its transaction. The two tabs leave one line between them.
func TestTwoTabsOpenOneReport(t *testing.T) {
	ctx := t.Context()
	st := openEmpty(t)
	r := st.Account()
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	const admin = "o_admin"
	if err := r.CreateAccount(ctx, &account.Account{ID: admin, Role: account.RoleOwner, Email: "a@example.com", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	rep := &account.Report{ID: "ar_tabs", AccountID: "o_other", Kind: account.ReportAccount, CreatedAt: now}
	if err := r.CreateAccountReport(ctx, rep); err != nil {
		t.Fatal(err)
	}
	if err := r.ClaimAccountReport(ctx, rep.ID, admin); err != nil {
		t.Fatal(err)
	}
	hs := &hookStore{Store: r, lockEntered: make(chan struct{}, 1)}
	svc := account.NewService(account.Deps{Store: hs, Settings: st.Settings(), Clock: kernel.NewFakeClock(now)})
	done := make(chan error, 1)
	var finished bool
	err := r.InTx(ctx, func(tx account.Repo) error {
		if err := tx.LockOwner(ctx, admin); err != nil {
			return err
		}
		if err := tx.AddAction(ctx, &account.Action{ID: "al_first", Actor: admin, Action: "report-open", Target: rep.ID, At: now}); err != nil {
			return err
		}
		go func() {
			_, err := svc.OpenReport(ctx, admin, rep.ID)
			done <- err
		}()
		select {
		case <-hs.lockEntered:
			return nil
		case err := <-done:
			finished = true
			return err
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !finished {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if lines, err := r.ListActions(ctx, nil, 200); err != nil || len(lines) != 1 {
		t.Fatalf("two tabs left %d lines, want one: %v", len(lines), err)
	}
}
