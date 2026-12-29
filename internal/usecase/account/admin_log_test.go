package account_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// adminLog is each action's newest entry, as "actor > target | detail".
func adminLog(t *testing.T, e *testkit.Env) map[string]string {
	t.Helper()
	log, err := e.Accounts.AdminLog(ctx, account.AdminLogQuery{})
	must(t, err)
	out := map[string]string{}
	for _, a := range log.Items {
		if out[a.Action] == "" {
			out[a.Action] = fmt.Sprintf("%s > %s | %s", a.Actor, a.Target, a.Detail)
		}
	}
	return out
}

func wantLine(t *testing.T, log map[string]string, action, want string) {
	t.Helper()
	if log[action] != want {
		t.Errorf("%s reads %q, want %q", action, log[action], want)
	}
}

func deletedAccount(id kernel.OwnerID) string {
	return "Deleted account " + string(id[len(id)-8:])
}

// An entry about an account that is gone says so, with a short id that tells
// two of them apart, and nothing of who it was.
func TestTheAdminLogSaysThatAnAccountIsDeleted(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	ana, _ := e.Member(t, "ana@example.com", account.RoleAdmin)
	mai, _ := e.Member(t, "mai@example.com", account.RoleMember)
	must(t, e.Accounts.Suspend(ctx, ana, mai, account.SuspendInput{Suspended: true}))
	wantLine(t, adminLog(t, e), "suspend", "ana@example.com > mai@example.com | ")
	must(t, e.Accounts.DeleteMember(ctx, owner, mai, "mai@example.com"))
	must(t, e.Accounts.DeleteSelf(ctx, ana, "ana@example.com"))

	log := adminLog(t, e)
	wantLine(t, log, "suspend", deletedAccount(ana)+" > "+deletedAccount(mai)+" | ")
	wantLine(t, log, "delete", "Owner > "+deletedAccount(mai)+" | ")
	wantLine(t, log, "delete-self", deletedAccount(ana)+" >  | ")
	if s := fmt.Sprint(log); strings.Contains(s, "ana@") || strings.Contains(s, "mai@") {
		t.Errorf("the log still names a deleted account: %s", s)
	}
}

// A revoked invite is named by its address, as the entry about sending it is.
// With the account that sent it, the invite is gone too.
func TestTheAdminLogSaysWhoseInviteWasRevoked(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	ana, _ := e.Member(t, "ana@example.com", account.RoleAdmin)
	inv, err := e.Accounts.Invite(ctx, ana, account.InviteInput{Email: "new@example.com"})
	must(t, err)
	must(t, e.Accounts.RevokeInvite(ctx, owner, inv.ID))
	wantLine(t, adminLog(t, e), "invite-revoke", "Owner > new@example.com | ")
	must(t, e.Accounts.DeleteMember(ctx, owner, ana, "ana@example.com"))
	wantLine(t, adminLog(t, e), "invite-revoke", "Owner > An invite from a deleted account | ")
}

// Reports of one kind have one title, so each entry about a report says
// which with the end of its id: who opened one and who settled it can be told
// from the entries about another.
func TestTheAdminLogTellsTwoReportsApart(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	chi, _ := e.Member(t, "chi@example.com", account.RoleMember)
	seen := map[string]bool{}
	for _, copyID := range []string{"c_1", "c_2"} {
		id, err := e.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportCopy, AccountID: chi, TargetRef: copyID,
			Title: "A copy sent to a person", Snapshot: "x"})
		must(t, err)
		_, err = e.Accounts.OpenReport(ctx, owner, id)
		must(t, err)
		must(t, e.Accounts.ResolveReport(ctx, owner, id, account.ReportResolveInput{Action: account.ReportDismissed}))
		want := "Owner > Report " + id[len(id)-8:] + " | A copy sent to a person"
		log := adminLog(t, e)
		wantLine(t, log, "report-open", want)
		wantLine(t, log, "report-dismissed", want)
		if seen[want] {
			t.Errorf("two reports read the same: %q", want)
		}
		seen[want] = true
		e.Clock.Advance(time.Minute)
	}
}

// An account that has no name and no address is no deleted one: it reads
// "Account" with the end of its id, not the whole id.
func TestTheAdminLogNamesAnAccountWithoutANameByItsShortID(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	const bare = kernel.OwnerID("o_abcdefghijklmnopqrstuvwx")
	must(t, e.Store.Account().CreateAccount(ctx, &account.Account{ID: bare, Role: account.RoleMember, CreatedAt: e.Clock.Now()}))
	must(t, e.Accounts.SetQuota(ctx, owner, bare, account.QuotaInput{MaxArtifacts: 3}))
	wantLine(t, adminLog(t, e), "quota", "Owner > Account qrstuvwx | artifacts 3, bytes 0")
}

// Every kind of entry about an account names it while it is there, and says
// that it is deleted afterwards.
func TestTheAdminLogNamesTheAccountOfEveryKindOfEntry(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	bao, _ := e.Person(t, "bao")
	must(t, e.Accounts.SetRole(ctx, owner, bao, account.RoleAdmin))
	must(t, e.Accounts.SetQuota(ctx, owner, bao, account.QuotaInput{MaxArtifacts: 3}))
	must(t, e.Accounts.RemoveHandle(ctx, owner, bao, "bao"))
	must(t, e.Accounts.Suspend(ctx, owner, bao, account.SuspendInput{Suspended: true}))
	must(t, e.Accounts.Suspend(ctx, owner, bao, account.SuspendInput{Suspended: false}))
	kinds := []string{"role", "quota", "handle-remove", "suspend", "unsuspend"}
	log := adminLog(t, e)
	for _, kind := range kinds {
		target, _, _ := strings.Cut(strings.TrimPrefix(log[kind], "Owner > "), " | ")
		if target == "" || strings.Contains(target, string(bao)[len(bao)-8:]) {
			t.Errorf("%s reads %q, want who it was about", kind, log[kind])
		}
	}
	must(t, e.Accounts.DeleteMember(ctx, owner, bao, "bao@example.com"))
	log = adminLog(t, e)
	for _, kind := range append(kinds, "delete") {
		if want := "Owner > " + deletedAccount(bao) + " | "; !strings.HasPrefix(log[kind], want) {
			t.Errorf("%s reads %q, want %q", kind, log[kind], want)
		}
	}
}

// Every entry can be reached, a page at a time, each once: also those of the
// same moment, and while new ones arrive.
func TestTheAdminLogIsReadPageByPage(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	mai, _ := e.Member(t, "mai@example.com", account.RoleMember)
	const entries = 205
	for i := range entries {
		if i%3 == 0 {
			e.Clock.Advance(time.Second)
		}
		must(t, e.Accounts.SetQuota(ctx, owner, mai, account.QuotaInput{MaxArtifacts: int64(i + 1)}))
	}
	first, err := e.Accounts.AdminLog(ctx, account.AdminLogQuery{})
	must(t, err)
	if len(first.Items) != 200 || first.Next == "" {
		t.Fatalf("the first page has %d entries, next %q", len(first.Items), first.Next)
	}
	seen := map[string]int{}
	q := account.AdminLogQuery{Limit: 50}
	for pages := 0; ; pages++ {
		page, err := e.Accounts.AdminLog(ctx, q)
		must(t, err)
		if len(page.Items) > 50 || pages > 5 {
			t.Fatalf("page %d has %d entries", pages, len(page.Items))
		}
		for _, a := range page.Items {
			if a.Action == "quota" {
				seen[a.Detail]++
			}
		}
		if page.Next == "" {
			break
		}
		q.Cursor = page.Next
		e.Clock.Advance(time.Second)
		must(t, e.Accounts.Suspend(ctx, owner, mai, account.SuspendInput{Suspended: pages%2 == 0}))
	}
	if len(seen) != entries {
		t.Errorf("%d of %d entries were reached", len(seen), entries)
	}
	for detail, n := range seen {
		if n != 1 {
			t.Errorf("%q came %d times", detail, n)
		}
	}
}

func TestTheAdminLogRefusesAPageItCannotRead(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	for _, q := range []account.AdminLogQuery{{Limit: -1}, {Limit: 201}, {Cursor: "x"}, {Cursor: "MTpycF94"}, {Cursor: "eDphbF94"}} {
		_, err := e.Accounts.AdminLog(ctx, q)
		wantKind(t, err, kernel.KindInvalid, fmt.Sprintf("%+v", q))
	}
}
