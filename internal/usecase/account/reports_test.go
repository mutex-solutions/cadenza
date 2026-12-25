package account_test

import (
	"context"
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

func (r closingRepo) SetAccountReportReason(ctx context.Context, id, reason string) (bool, error) {
	if _, err := r.CloseAccountReport(ctx, id, account.ReportDismissed, "", testkit.Start); err != nil {
		return false, err
	}
	return r.Repo.SetAccountReportReason(ctx, id, reason)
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
