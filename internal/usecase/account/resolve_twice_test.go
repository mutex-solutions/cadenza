package account_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// reported is a server with one report, opened by its handler.
func reported(t *testing.T) (e *testkit.Env, admin, about kernel.OwnerID, id string) {
	t.Helper()
	e = testkit.New(t)
	admin, _ = e.Public(t)
	about, _ = e.Member(t, "alex@acme.dev", account.RoleMember)
	return e, admin, about, openReport(t, e, admin, about, "c_1")
}

func openReport(t *testing.T, e *testkit.Env, admin, about kernel.OwnerID, target string) string {
	t.Helper()
	id, err := e.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportCopy, AccountID: about, TargetRef: target, Snapshot: "text"})
	must(t, err)
	_, err = e.Accounts.OpenReport(ctx, admin, id)
	must(t, err)
	return id
}

func logged(t *testing.T, e *testkit.Env, action string) (n int) {
	t.Helper()
	all, err := e.Store.Account().ListActions(ctx, nil, 200)
	must(t, err)
	for _, a := range all {
		if a.Action == action {
			n++
		}
	}
	return n
}

// The same answer to a report twice is one answer, with one line in the log
// and one suspension; a different one hears where the report stands.
func TestTheSameAnswerToAReportTwiceIsOneAnswer(t *testing.T) {
	for action, says := range map[string]string{
		account.ReportDismissed: "it was dismissed already",
		account.ReportRemoved:   "the copy was removed already",
		account.ReportSuspended: "the account was suspended already",
	} {
		t.Run(action, func(t *testing.T) {
			e, admin, _, id := reported(t)
			ended := 0
			e.Accounts.OnDisable(func(context.Context, kernel.OwnerID) error { ended++; return nil })
			for range 2 {
				must(t, e.Accounts.ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: action, Note: "why"}))
			}
			if n := logged(t, e, "report-"+action); n != 1 {
				t.Errorf("logged %d times", n)
			}
			if want := logged(t, e, "suspend"); ended != want || want > 1 {
				t.Errorf("suspended %d times, sign-ins ended %d times", want, ended)
			}
			other := account.ReportDismissed
			if action == other {
				other = account.ReportSuspended
			}
			err := e.Accounts.ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: other})
			wantKind(t, err, kernel.KindConflict, "a different answer")
			if !strings.Contains(err.Error(), says) {
				t.Errorf("a different answer hears %v", err)
			}
		})
	}
}

// overtaken lets another admin's answer through between this one's reading of
// the report and its change.
type overtaken struct {
	account.Store
	other func()
}

func (o *overtaken) run() {
	if other := o.other; other != nil {
		o.other = nil
		other()
	}
}

func (o *overtaken) GetAccountReport(ctx context.Context, id string) (*account.Report, error) {
	rep, err := o.Store.GetAccountReport(ctx, id)
	o.run()
	return rep, err
}

func (o *overtaken) InTx(ctx context.Context, fn func(account.Repo) error) error {
	o.run()
	return o.Store.InTx(ctx, fn)
}

// Two tabs answer a report at the same moment: the one that comes second does
// nothing to the account, and its answer is no error only if it is the same.
func TestTwoAnswersToAReportAtTheSameMoment(t *testing.T) {
	for name, c := range map[string]struct {
		first, second string
		conflict      bool
	}{
		"the same":     {account.ReportSuspended, account.ReportSuspended, false},
		"another":      {account.ReportDismissed, account.ReportSuspended, true},
		"another copy": {account.ReportDismissed, account.ReportRemoved, true},
	} {
		t.Run(name, func(t *testing.T) {
			e, admin, about, id := reported(t)
			removed := &remover{}
			store := &overtaken{Store: e.Store.Account()}
			svc := account.NewService(account.Deps{Store: store, Settings: e.Store.Settings(), Clock: e.Clock, Remover: removed})
			ended := 0
			svc.OnDisable(func(context.Context, kernel.OwnerID) error { ended++; return nil })
			store.other = func() {
				must(t, svc.ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: c.first}))
			}
			err := svc.ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: c.second})
			if c.conflict {
				wantKind(t, err, kernel.KindConflict, "a different answer at the same moment")
			} else {
				must(t, err)
			}
			want := 0
			if c.first == account.ReportSuspended {
				want = 1
			}
			if n := logged(t, e, "suspend"); n != want || ended != want || removed.times != 0 {
				t.Errorf("suspended %d times, ended %d, want %d; removed %d copies", n, ended, want, removed.times)
			}
			if svc.Suspended(about) != (want == 1) {
				t.Errorf("suspended: %v", svc.Suspended(about))
			}
		})
	}
}

// remover counts the copies it is asked to remove, or fails.
type remover struct {
	account.Remover
	times int
	fail  error
}

func (r *remover) RemoveReported(context.Context, account.Repo, account.Report, *eventlog.Batch) error {
	r.times++
	return r.fail
}

// An answer that can't be carried out leaves the report open.
func TestAnAnswerThatFailsLeavesTheReportOpen(t *testing.T) {
	e, admin, _, id := reported(t)
	svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Clock: e.Clock,
		Remover: &remover{fail: errors.New("disk full")}})
	if err := svc.ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: account.ReportRemoved}); err == nil {
		t.Fatal("a failed removal is no error")
	}
	owner := openReport(t, e, admin, admin, "c_2")
	wantKind(t, svc.ResolveReport(ctx, admin, owner, account.ReportResolveInput{Action: account.ReportSuspended}),
		kernel.KindForbidden, "suspending the owner")
	wantKind(t, svc.ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: "open"}), kernel.KindInvalid, "an answer there is not")
	for _, id := range []string{id, owner} {
		rep, err := e.Store.Account().GetAccountReport(ctx, id)
		must(t, err)
		if rep.Status != account.ReportOpen {
			t.Errorf("the report is %s", rep.Status)
		}
	}
	if n := logged(t, e, "report-removed") + logged(t, e, "suspend"); n != 0 {
		t.Errorf("%d lines in the log for answers that failed", n)
	}
}

// lostRace has another connection close the report, with its own answer,
// after this one read it as open, as can happen on Postgres.
type lostRace struct {
	account.Store
	answer string
}

func (s lostRace) InTx(ctx context.Context, fn func(account.Repo) error) error {
	return s.Store.InTx(ctx, func(r account.Repo) error { return fn(lostRaceRepo{r, s.answer}) })
}

type lostRaceRepo struct {
	account.Repo
	answer string
}

func (r lostRaceRepo) CloseAccountReport(ctx context.Context, id string, by kernel.OwnerID, status, note string, at time.Time) (bool, error) {
	if ok, err := r.Repo.CloseAccountReport(ctx, id, by, r.answer, "first", at); err != nil || !ok {
		return ok, err
	}
	return r.Repo.CloseAccountReport(ctx, id, by, status, note, at)
}

// An answer does nothing before its report is closed with it.
func TestAnAnswerThatLosesTheRaceDoesNothing(t *testing.T) {
	for _, first := range []string{account.ReportSuspended, account.ReportDismissed} {
		t.Run(first, func(t *testing.T) {
			e, admin, about, id := reported(t)
			svc := account.NewService(account.Deps{Store: lostRace{e.Store.Account(), first}, Settings: e.Store.Settings(), Clock: e.Clock})
			err := svc.ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: account.ReportSuspended})
			if first == account.ReportSuspended {
				must(t, err)
			} else {
				wantKind(t, err, kernel.KindConflict, "a different answer")
			}
			if svc.Suspended(about) || logged(t, e, "suspend") != 0 {
				t.Error("the answer that lost suspended the account")
			}
		})
	}
}

// When the sign-ins could not be ended after a suspension, the same answer
// again ends them, once; never after somebody ended the suspension.
func TestTheSameAnswerEndsTheSignInsThatWereLeft(t *testing.T) {
	for _, lifted := range []bool{false, true} {
		t.Run(fmt.Sprintf("lifted meanwhile: %v", lifted), func(t *testing.T) {
			e, admin, about, id := reported(t)
			tries, fail := 0, errors.New("disk full")
			e.Accounts.OnDisable(func(context.Context, kernel.OwnerID) error { tries++; return fail })
			answer := func() error {
				return e.Accounts.ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: account.ReportSuspended})
			}
			if err := answer(); err == nil {
				t.Fatal("sign-ins that were not ended are no error")
			}
			want := 2
			if lifted {
				_ = e.Accounts.Suspend(ctx, admin, about, account.SuspendInput{})
			}
			fail = nil
			must(t, answer())
			must(t, answer())
			if tries != want || e.Accounts.Suspended(about) == lifted {
				t.Errorf("tried %d times, want %d; suspended: %v", tries, want, e.Accounts.Suspended(about))
			}
			if n := logged(t, e, "report-suspended"); n != 1 {
				t.Errorf("logged %d times", n)
			}
		})
	}
}

// afterCommit is a store that runs after once, between the next commit and
// what its caller does with it.
type afterCommit struct {
	account.Store
	after func()
}

func (s *afterCommit) InTx(ctx context.Context, fn func(account.Repo) error) error {
	err := s.Store.InTx(ctx, fn)
	if after := s.after; err == nil && after != nil {
		s.after = nil
		after()
	}
	return err
}

// An account enabled right after a suspension was stored stays enabled,
// whether the account was just suspended or the same answer to a report came
// again; a repeated answer ends nobody's sign-ins then.
func TestEnablingWinsOverASuspensionStoredBefore(t *testing.T) {
	for _, again := range []bool{false, true} {
		t.Run(fmt.Sprintf("the same answer again: %v", again), func(t *testing.T) {
			e, admin, about, id := reported(t)
			store := &afterCommit{Store: e.Store.Account()}
			svc := account.NewService(account.Deps{Store: store, Settings: e.Store.Settings(), Clock: e.Clock})
			tries, fail := 0, errors.New("disk full")
			svc.OnDisable(func(context.Context, kernel.OwnerID) error { tries++; return fail })
			answer := func() error {
				return svc.ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: account.ReportSuspended})
			}
			if again && answer() == nil {
				t.Fatal("sign-ins that were not ended are no error")
			}
			fail = nil
			store.after = func() { must(t, svc.Suspend(ctx, admin, about, account.SuspendInput{})) }
			must(t, answer())
			stored, err := store.SuspendedAccounts(ctx)
			must(t, err)
			if len(stored) != 0 || svc.Suspended(about) || tries != 2 {
				t.Errorf("stored as suspended: %v, treated as suspended: %v, sign-ins ended %d times, want none, false, 2", stored, svc.Suspended(about), tries)
			}
		})
	}
}

// unreadable is a store whose accounts can't be read outside a transaction.
type unreadable struct{ account.Store }

func (unreadable) GetAccount(context.Context, kernel.OwnerID) (*account.Account, error) {
	return nil, errors.New("disk full")
}

// A stored suspension counts also when the account can't be read after it.
func TestASuspensionCountsWhenTheAccountCantBeReadAfterIt(t *testing.T) {
	e, admin, about, _ := reported(t)
	svc := account.NewService(account.Deps{Store: unreadable{e.Store.Account()}, Settings: e.Store.Settings(), Clock: e.Clock})
	ended := 0
	svc.OnDisable(func(context.Context, kernel.OwnerID) error { ended++; return nil })
	must(t, svc.Suspend(ctx, admin, about, account.SuspendInput{Suspended: true}))
	if !svc.Suspended(about) || ended != 1 {
		t.Errorf("treated as suspended: %v, sign-ins ended %d times", svc.Suspended(about), ended)
	}
}
