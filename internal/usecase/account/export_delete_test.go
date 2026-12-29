package account_test

import (
	"context"
	"errors"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// deletingArchive runs during while an account is being deleted.
type deletingArchive struct {
	account.Archive
	during func() error
}

func (a deletingArchive) DeleteAccount(ctx context.Context, d account.Deletion) ([]string, error) {
	if err := a.during(); err != nil {
		return nil, err
	}
	return a.Archive.DeleteAccount(ctx, d)
}

// An export can't begin while its account is being deleted, and its page hears
// that it failed. A deletion that failed leaves exporting as it was.
func TestNoExportBeginsWhileTheAccountIsDeleted(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	id, _ := e.Member(t, "mai@example.com", account.RoleMember)
	down := errors.New("the database is away")
	var svc *account.Service
	svc = account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Blobs: e.Blobs, Clock: e.Clock,
		Archive: deletingArchive{e.Store.Archive(), func() error {
			_, err := svc.StartExport(id, "late")
			wantKind(t, err, kernel.KindConflict, "an export during the deletion")
			if st := svc.ExportStatus(id, "late"); st.State != account.ExportFailed {
				t.Errorf("the page of the refused export hears %+v", st)
			}
			wantKind(t, svc.DeleteSelf(ctx, id, "mai@example.com"), kernel.KindConflict, "a second deletion during the first")
			return down
		}}})
	if err := svc.DeleteSelf(ctx, id, "mai@example.com"); !errors.Is(err, down) {
		t.Fatalf("the deletion: %v", err)
	}
	release, err := svc.StartExport(id, "again")
	must(t, err)
	release()
}

// Somebody else's export doesn't hold up an admin: a member could keep the
// account by exporting again and again.
func TestAdminDeletesAMemberWhoExports(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	id, _ := e.Member(t, "mai@example.com", account.RoleMember)
	release, err := e.Accounts.StartExport(id, "one")
	must(t, err)
	defer release()
	must(t, e.Accounts.DeleteMember(ctx, owner, id, "mai@example.com"))
}

// A report outlives the account that sent it: the admins keep what it says and
// the name it gave, and nothing leads to the account any more.
func TestAReportOutlivesItsReportersAccount(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	mai, _ := e.Member(t, "mai@example.com", account.RoleMember)
	id, err := e.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportCopy, AccountID: owner, TargetRef: "c_1", Reason: "spam", Reporter: "Mai", By: mai})
	must(t, err)
	must(t, e.Accounts.DeleteMember(ctx, owner, mai, "mai@example.com"))
	rep, err := e.Store.Account().GetAccountReport(ctx, id)
	must(t, err)
	if rep.ReporterID != "" || rep.Reporter != "Mai" || rep.Reason != "spam" || rep.Status != account.ReportOpen {
		t.Errorf("the report is now %+v", rep)
	}
}
