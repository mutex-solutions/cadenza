package account_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/testkit/memuse"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// The admins read who reported by the first 80 characters, not bytes.
func TestAReportersNameIsCutByCharacters(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	alex, _ := e.Member(t, "alex@acme.dev", account.RoleMember)
	name := strings.Repeat("ế", 80)
	_, err := e.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportCopy, AccountID: alex, TargetRef: "c_1", Title: "t", Reporter: name + "ế"})
	must(t, err)
	list, err := e.Accounts.Reports(ctx, owner)
	must(t, err)
	if len(list.Reports) != 1 || list.Reports[0].Reporter != name {
		t.Fatalf("reports = %+v", list.Reports)
	}
}

// A report names a copy by its whole title: up to 200 characters as people see them.
func TestAReportedTitleIsCountedAsPeopleSeeIt(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	alex, _ := e.Member(t, "alex@acme.dev", account.RoleMember)
	title := strings.Repeat("🇻🇳", 200)
	_, err := e.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportCopy, AccountID: alex, TargetRef: "c_1", Title: title + "🇻🇳", Reporter: "r"})
	must(t, err)
	list, err := e.Accounts.Reports(ctx, owner)
	must(t, err)
	if len(list.Reports) != 1 || list.Reports[0].Title != title {
		t.Fatalf("reports = %+v", list.Reports)
	}
}

func TestAReportWithVeryLongNamesCostsLittle(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	alex, _ := e.Member(t, "alex@acme.dev", account.RoleMember)
	long := strings.Repeat("e\u0302\u0301", 200_000)
	var err error
	n := memuse.Of(func() {
		_, err = e.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportCopy, AccountID: alex, TargetRef: "c_1", Title: long, Reporter: long})
	})
	if err != nil || n > 1<<20 {
		t.Fatalf("%d KB, %v", n>>10, err)
	}
}
