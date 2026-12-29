package account_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// The admins' log says once an hour that an admin opened a report, for each
// admin's own reports.
func TestOpeningAReportAgainIsNoNews(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	chi, _ := e.Member(t, "chi@acme.dev", account.RoleMember)
	report := func(ref string) string {
		t.Helper()
		id, err := e.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportCopy, AccountID: chi, TargetRef: ref, Reason: "x", Snapshot: "text", By: owner})
		must(t, err)
		return id
	}
	first, second := report("c_1"), report("c_2")
	opened := func(ids ...string) int {
		t.Helper()
		for _, id := range ids {
			_, err := e.Accounts.OpenReport(ctx, owner, id)
			must(t, err)
		}
		all, err := e.Store.Account().ListActions(ctx, nil, 200)
		must(t, err)
		n := 0
		for _, a := range all {
			if a.Action == "report-open" {
				n++
			}
		}
		return n
	}
	if n := opened(first, first, second, first); n != 2 {
		t.Errorf("two reports opened: %d lines", n)
	}
	e.Clock.Advance(59 * time.Minute)
	if n := opened(first); n != 2 {
		t.Errorf("again within the hour: %d lines", n)
	}
	e.Clock.Advance(time.Minute)
	if n := opened(first); n != 3 {
		t.Errorf("an hour later: %d lines", n)
	}
}
