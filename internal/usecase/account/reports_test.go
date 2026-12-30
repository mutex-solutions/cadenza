package account_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// closingStore lets an admin close a report in the moment before a reason is
// added to it, as another connection can on Postgres.
type closingStore struct{ account.Store }

func (s closingStore) InTx(ctx context.Context, fn func(account.Repo) error) error {
	return s.Store.InTx(ctx, func(r account.Repo) error { return fn(closingRepo{r}) })
}

type closingRepo struct{ account.Repo }

func (r closingRepo) AddToAccountReport(ctx context.Context, id, reason string, seen int) (bool, error) {
	if _, err := r.CloseAccountReport(ctx, id, "", account.ReportDismissed, "", testkit.Start); err != nil {
		return false, err
	}
	return r.Repo.AddToAccountReport(ctx, id, reason, seen)
}

// A reason given while an admin closes the report is not lost: it is a new
// report, and the admins are told.
func TestAReasonGivenWhileTheReportClosesIsANewReport(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	alex, _ := e.Member(t, "alex@acme.dev", account.RoleMember)
	chi, _ := e.Member(t, "chi@acme.dev", account.RoleMember)
	svc := account.NewService(account.Deps{Store: closingStore{e.Store.Account()}, Settings: e.Store.Settings(), Clock: e.Clock})
	var told []string
	svc.OnReport(func(_ context.Context, id string, _ kernel.OwnerID) { told = append(told, id) })
	in := account.NewReport{Kind: account.ReportCopy, AccountID: alex, TargetRef: "c_1", Reason: "first", Snapshot: "text", By: chi}
	first, err := svc.FileReport(ctx, in)
	must(t, err)
	in.Reason = "second"
	second, err := svc.FileReport(ctx, in)
	must(t, err)

	if first == second || len(told) != 2 || told[1] != second {
		t.Fatalf("reports %q and %q; the admins were told about %v", first, second, told)
	}
	for id, want := range map[string][2]string{first: {account.ReportDismissed, "first"}, second: {account.ReportOpen, "second"}} {
		got, err := e.Store.Account().GetAccountReport(ctx, id)
		must(t, err)
		if got.Status != want[0] || got.Reason != want[1] {
			t.Fatalf("report %s is %s with reason %q, want %v", id, got.Status, got.Reason, want)
		}
	}
}

// An admin somebody reported doesn't learn who did it: not from the name, nor
// from what they wrote. The admins who can handle it see both, and so does an
// admin with nobody else to handle it.
func TestAReportedAdminDoesNotSeeWhoReportedThem(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	mai, _ := e.Member(t, "mai@acme.dev", account.RoleAdmin)
	chi, _ := e.Member(t, "chi@acme.dev", account.RoleMember)
	_, err := e.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportAccount, AccountID: owner, TargetRef: "c_1",
		Title: "A copy sent to a person", Reason: "I am Chi, she wrote to me", Reporter: "Chi", By: chi})
	must(t, err)
	seenBy := func(admin kernel.OwnerID) account.ReportSummary {
		t.Helper()
		list, err := e.Accounts.Reports(ctx, admin)
		must(t, err)
		if len(list.Reports) != 1 {
			t.Fatalf("reports = %+v", list.Reports)
		}
		return list.Reports[0]
	}
	if r := seenBy(owner); r.Reporter != "" || r.Reason != "" || !r.Own {
		t.Errorf("the reported admin sees %+v", r)
	}
	if r := seenBy(mai); r.Reporter != "Chi" || r.Reason != "I am Chi, she wrote to me" || r.Own {
		t.Errorf("another admin sees %+v", r)
	}
	must(t, e.Accounts.Suspend(ctx, owner, mai, account.SuspendInput{Suspended: true, Reason: "test"}))
	if r := seenBy(owner); r.Reporter != "Chi" || r.Own {
		t.Errorf("the only admin who can act sees %+v", r)
	}
}

// An admin's note is counted in characters: a long Vietnamese one is kept
// whole.
func TestAnAdminsNoteIsKeptInEveryLanguage(t *testing.T) {
	e, admin, _, id := reported(t)
	note := strings.Repeat("ế", 1000)
	must(t, e.Accounts.ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: account.ReportDismissed, Note: note}))
	rep, err := e.Store.Account().GetAccountReport(ctx, id)
	must(t, err)
	if rep.Note != note {
		t.Fatalf("%d of %d bytes of the note are kept", len(rep.Note), len(note))
	}
}
