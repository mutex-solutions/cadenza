package account_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit"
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
