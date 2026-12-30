package account_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func tokenOf(t *testing.T, link string) string {
	t.Helper()
	_, tok, ok := strings.Cut(link, account.InvitePath)
	if !ok || !strings.HasPrefix(tok, account.PrefixInvite) {
		t.Fatalf("invite link %q", link)
	}
	return tok
}

// An invite is emailed with its link; the person it was sent to signs up
// with it once, with the role it gave.
func TestInviteAndAccept(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	out, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: " Mai@Acme.dev", Role: account.RoleAdmin})
	must(t, err)
	mail := e.Mail.Last()
	if !out.Emailed || mail.To != "mai@acme.dev" || !strings.Contains(mail.Text, out.Link) || !strings.HasPrefix(out.Link, "https://cadenza.test/invite/") {
		t.Fatalf("invite %+v, mail %+v", out, mail)
	}
	tok := tokenOf(t, out.Link)
	info, err := e.Accounts.CheckInvite(ctx, tok)
	must(t, err)
	if info.Email != "mai@acme.dev" || info.Role != account.RoleAdmin {
		t.Fatalf("info = %+v", info)
	}
	list, err := e.Accounts.Invites(ctx)
	must(t, err)
	if len(list.Invites) != 1 {
		t.Fatalf("invites = %+v", list)
	}
	_, err = e.Accounts.AcceptInvite(ctx, tok, "someone@else.dev", "X")
	wantKind(t, err, kernel.KindForbidden, "accepting with another address")
	a, err := e.Accounts.AcceptInvite(ctx, tok, "mai@acme.dev", "Mai Tran")
	must(t, err)
	if a.Role != account.RoleAdmin || a.Email != "mai@acme.dev" || a.Name != "Mai Tran" {
		t.Fatalf("account = %+v", a)
	}
	_, err = e.Accounts.AcceptInvite(ctx, tok, "mai@acme.dev", "Mai")
	wantKind(t, err, kernel.KindNotFound, "an invite used twice")
	if n := e.Accounts.Invited(); n != 1 || e.Accounts.SignedUp() != 0 {
		t.Fatalf("%d invited accounts counted, want 1", n)
	}
	_, err = e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "mai@acme.dev"})
	wantKind(t, err, kernel.KindConflict, "inviting someone with an account")
	if found, err := e.Accounts.ByEmail(ctx, "MAI@acme.dev"); err != nil || found.ID != a.ID {
		t.Fatalf("by email: %v %v", found, err)
	}
}

// A pending, unverified address on another account does not count as an
// account, so an invite to it goes through; Me shows the pending address.
func TestPendingEmailDoesNotBlockInvite(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	squat, _ := e.Member(t, "squat@acme.dev", account.RoleMember)
	must(t, e.Signin.SetEmail(ctx, squat, "mai@acme.dev"))
	out, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "mai@acme.dev"})
	must(t, err)
	if out.Email != "mai@acme.dev" {
		t.Fatalf("invite = %+v", out)
	}
	me, err := e.Accounts.Me(ctx, squat)
	must(t, err)
	if me.Email != "squat@acme.dev" || me.PendingEmail != "mai@acme.dev" {
		t.Fatalf("me with pending email = %+v", me)
	}
	a, err := e.Accounts.AcceptInvite(ctx, tokenOf(t, out.Link), "mai@acme.dev", "Mai")
	must(t, err)
	if a.Email != "mai@acme.dev" {
		t.Fatalf("accepted account = %+v", a)
	}
}

func TestInviteNeedsEmailSignIn(t *testing.T) {
	for _, reason := range []string{"no mail", "no sign-in mail", "email code off"} {
		t.Run(reason, func(t *testing.T) {
			e := testkit.New(t)
			owner, token := e.Public(t)
			switch reason {
			case "no mail":
				e.Mail.Off = true
			case "no sign-in mail":
				e.SigninMail.Off = true
			default:
				p, err := e.Access.Authenticate(ctx, token)
				must(t, err)
				_, err = e.Signin.SetSettings(ctx, p, access.SigninSettings{Passkey: true})
				must(t, err)
			}
			_, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "mai@acme.dev"})
			wantKind(t, err, kernel.KindConflict, reason)
			if !strings.Contains(err.Error(), "email invites require email sign-in") {
				t.Errorf("only email invites need email: %v", err)
			}
			if !strings.Contains(err.Error(), "Email code") {
				t.Errorf("missing fix: %v", err)
			}
			list, err := e.Accounts.Invites(ctx)
			must(t, err)
			if len(list.Invites) != 0 || len(e.Mail.Sent) != 0 {
				t.Fatal("stored or emailed an unusable invite")
			}
		})
	}
}

func TestInviteExpiresAndRevokes(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	out, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "alex@acme.dev"})
	must(t, err)
	if !out.Emailed || out.Role != account.RoleMember {
		t.Fatal("expected a member invitation by email")
	}
	e.Clock.Advance(account.InviteTTL + time.Minute)
	_, err = e.Accounts.CheckInvite(ctx, tokenOf(t, out.Link))
	wantKind(t, err, kernel.KindNotFound, "an expired invite")
	second, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "alex@acme.dev"})
	must(t, err)
	must(t, e.Accounts.RevokeInvite(ctx, owner, second.ID))
	wantKind(t, e.Accounts.RevokeInvite(ctx, owner, second.ID), kernel.KindNotFound, "revoking twice")
	_, err = e.Accounts.AcceptInvite(ctx, tokenOf(t, second.Link), "alex@acme.dev", "")
	wantKind(t, err, kernel.KindNotFound, "a cancelled invite")
}

// Each inviter sends a limited number a day, and an address that stopped
// invites gets none again.
// An address with an invite waiting gets no second one: Resend it instead.
// Once it is revoked or runs out, it can be invited again.
func TestInviteOncePerAddress(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	first, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "x@example.com"})
	must(t, err)
	_, err = e.Accounts.Invite(ctx, owner, account.InviteInput{Email: " X@Example.com"})
	wantKind(t, err, kernel.KindConflict, "a second invite to a pending address")
	list, err := e.Accounts.Invites(ctx)
	must(t, err)
	if len(list.Invites) != 1 {
		t.Fatalf("invites = %+v", list.Invites)
	}
	must(t, e.Accounts.RevokeInvite(ctx, owner, first.ID))
	_, err = e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "x@example.com"})
	must(t, err)
}

func TestInviteLimitsAndStop(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	var last account.InviteOutput
	for i := range account.DefaultInvitesPerDay {
		out, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "p" + string(rune('a'+i)) + "@x.dev"})
		must(t, err)
		last = out
	}
	_, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "late@x.dev"})
	wantKind(t, err, kernel.KindForbidden, "one invite over the daily limit")
	e.Clock.Advance(25 * time.Hour)
	must(t, e.Accounts.StopInvites(ctx, tokenOf(t, last.Link)))
	_, err = e.Accounts.Invite(ctx, owner, account.InviteInput{Email: last.Email})
	wantKind(t, err, kernel.KindForbidden, "inviting an address that stopped invites")
	_, err = e.Accounts.CheckInvite(ctx, tokenOf(t, last.Link))
	wantKind(t, err, kernel.KindNotFound, "the stopped invite's link")
	_, err = e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "not an address"})
	wantKind(t, err, kernel.KindInvalid, "a bad address")
	_, err = e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "ok@x.dev", Role: account.RoleOwner})
	wantKind(t, err, kernel.KindInvalid, "inviting an owner")
}

// A report's snapshot is seen only by the admin handling it.
func TestReportsShowTheSnapshotToOneAdmin(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	mai, _ := e.Member(t, "mai@acme.dev", account.RoleAdmin)
	alex, _ := e.Member(t, "alex@acme.dev", account.RoleMember)
	id, err := e.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportCopy, AccountID: alex, TargetRef: "c_1",
		Title: "Free crypto airdrop", Reason: "scam", Snapshot: "Connect your wallet to claim 500 tokens"})
	must(t, err)
	list, err := e.Accounts.Reports(ctx, owner)
	must(t, err)
	if len(list.Reports) != 1 || list.Reports[0].Reporter != "a visitor" || list.Reports[0].AccountName != "alex@acme.dev" {
		t.Fatalf("reports = %+v", list.Reports)
	}
	view, err := e.Accounts.OpenReport(ctx, mai, id)
	must(t, err)
	if view.Snapshot != "Connect your wallet to claim 500 tokens" || view.HandledBy != "mai@acme.dev" {
		t.Fatalf("view = %+v", view)
	}
	_, err = e.Accounts.OpenReport(ctx, owner, id)
	wantKind(t, err, kernel.KindForbidden, "a second admin opening the snapshot")
	wantKind(t, e.Accounts.ResolveReport(ctx, owner, id, account.ReportResolveInput{Action: account.ReportDismissed}),
		kernel.KindForbidden, "closing a report someone else handles")
	must(t, e.Accounts.ResolveReport(ctx, mai, id, account.ReportResolveInput{Action: account.ReportRemoved}))
	id, err = e.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportCopy, AccountID: alex, TargetRef: "c_2", Title: "Again"})
	must(t, err)
	_, err = e.Accounts.OpenReport(ctx, mai, id)
	must(t, err)
	must(t, e.Accounts.ResolveReport(ctx, mai, id, account.ReportResolveInput{Action: account.ReportSuspended}))
	if !e.Accounts.Suspended(alex) {
		t.Fatal("suspending from a report must suspend the account")
	}
	wantKind(t, e.Accounts.ResolveReport(ctx, mai, id, account.ReportResolveInput{Action: account.ReportDismissed}),
		kernel.KindConflict, "closing twice")
	_, err = e.Accounts.FileReport(ctx, account.NewReport{Kind: "page"})
	wantKind(t, err, kernel.KindInvalid, "an unknown kind")
}

// An admin leaves a report about their own account to the other admins, and
// handles it only as the server's one admin.
func TestReportsAboutAnAdminGoToTheOthers(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	about := account.NewReport{Kind: account.ReportCopy, AccountID: owner, TargetRef: "c_1", Snapshot: "text"}
	id, err := e.Accounts.FileReport(ctx, about)
	must(t, err)
	_, err = e.Accounts.OpenReport(ctx, owner, id)
	must(t, err)

	mai, _ := e.Member(t, "mai@acme.dev", account.RoleAdmin)
	dismiss := account.ReportResolveInput{Action: account.ReportDismissed}
	_, err = e.Accounts.OpenReport(ctx, owner, id)
	wantKind(t, err, kernel.KindForbidden, "opening a report about oneself")
	wantKind(t, e.Accounts.ResolveReport(ctx, owner, id, dismiss), kernel.KindForbidden, "deciding a report about oneself")
	_, err = e.Accounts.OpenReport(ctx, mai, id)
	must(t, err)
	must(t, e.Accounts.ResolveReport(ctx, mai, id, dismiss))

	must(t, e.Accounts.Suspend(ctx, owner, mai, account.SuspendInput{Suspended: true}))
	id, err = e.Accounts.FileReport(ctx, about)
	must(t, err)
	_, err = e.Accounts.OpenReport(ctx, owner, id)
	must(t, err)
	must(t, e.Accounts.ResolveReport(ctx, owner, id, dismiss))
}

// Opening a closed report never changes who handled it, nor shows its
// snapshot to another admin.
func TestClosedReportStaysWithItsHandler(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	id, err := e.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportCopy, AccountID: owner, TargetRef: "c_1", Snapshot: "text"})
	must(t, err)
	_, err = e.Accounts.OpenReport(ctx, owner, id)
	must(t, err)
	must(t, e.Accounts.ResolveReport(ctx, owner, id, account.ReportResolveInput{Action: account.ReportDismissed}))

	mai, _ := e.Member(t, "mai@acme.dev", account.RoleAdmin)
	view, err := e.Accounts.OpenReport(ctx, mai, id)
	wantKind(t, err, kernel.KindForbidden, "a later admin opening a closed report")
	if !strings.Contains(err.Error(), "another admin closed this report") {
		t.Errorf("a closed report says: %v", err)
	}
	if view.Snapshot != "" {
		t.Errorf("the later admin sees the snapshot %q", view.Snapshot)
	}
	list, err := e.Accounts.Reports(ctx, owner)
	must(t, err)
	if by := list.Reports[0].HandledBy; by == "mai@acme.dev" {
		t.Errorf("the closed report is now handled by %s", by)
	}
}

// Only the owner makes admins: an admin can invite members, not admins, and
// can't cancel an admin's invite (as changeOther keeps admins' accounts the owner's).
func TestOnlyTheOwnerInvitesAdmins(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	admin, _ := e.Member(t, "admin@acme.dev", account.RoleAdmin)
	_, err := e.Accounts.Invite(ctx, admin, account.InviteInput{Email: "new-admin@acme.dev", Role: account.RoleAdmin})
	wantKind(t, err, kernel.KindForbidden, "an admin inviting an admin")
	member, err := e.Accounts.Invite(ctx, admin, account.InviteInput{Email: "member@acme.dev"})
	must(t, err)
	owners, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "second-admin@acme.dev", Role: account.RoleAdmin})
	must(t, err)
	wantKind(t, e.Accounts.RevokeInvite(ctx, admin, owners.ID), kernel.KindForbidden, "an admin cancelling an admin's invite")
	must(t, e.Accounts.RevokeInvite(ctx, admin, member.ID))
	must(t, e.Accounts.RevokeInvite(ctx, owner, owners.ID))
}

// An invite to someone who then joined another way (open sign-up) no longer
// shows as pending; an invite to an address only pending elsewhere still does.
func TestInviteLeavesPendingOnceThePersonJoined(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	_, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "mai@acme.dev"})
	must(t, err)
	_, err = e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "bao@acme.dev"})
	must(t, err)
	e.Member(t, "Mai@Acme.dev", account.RoleMember)
	list, err := e.Accounts.Invites(ctx)
	must(t, err)
	if len(list.Invites) != 1 || list.Invites[0].Email != "bao@acme.dev" {
		t.Fatalf("pending invites after mai joined: %+v", list.Invites)
	}
}

// brokenMailer is a mail server that refuses every message.
type brokenMailer struct{}

func (brokenMailer) Enabled() bool { return true }

func (brokenMailer) Send(context.Context, account.Mail) error {
	return errors.New("the mail server refused the sign-in")
}

// An invite whose email fails stands, says it was not emailed, and leaves the
// reason in the log, without the address, for the operator.
func TestAnInviteEmailThatFailsIsLogged(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	var logged bytes.Buffer
	svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Mailer: brokenMailer{}, Clock: e.Clock,
		Config: account.Config{PublicURL: e.BaseURL}, Log: slog.New(slog.NewTextHandler(&logged, nil))})
	svc.UseInviteSignIn(func(context.Context) (bool, error) { return true, nil })
	must(t, svc.Load(ctx))
	out, err := svc.Invite(ctx, owner, account.InviteInput{Email: "mai@acme.dev"})
	must(t, err)
	if out.Emailed || out.Link == "" {
		t.Fatalf("invite = %+v", out)
	}
	if l := logged.String(); !strings.Contains(l, "the mail server refused the sign-in") || strings.Contains(l, "mai@acme.dev") {
		t.Fatalf("log = %q", l)
	}
}

func TestInviteLinksShareEmailLimitAndDefaultQuota(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Mailer: e.Mail, Clock: e.Clock,
		Config: account.Config{PublicURL: e.BaseURL, InvitesPerDay: 3, DefaultQuota: account.Quota{MaxArtifacts: 7, MaxBytes: 1000}}})
	must(t, svc.Load(ctx))
	svc.UseInviteSignIn(e.Signin.CanAcceptInvites)
	_, err := svc.Invite(ctx, owner, account.InviteInput{Email: "one@example.org"})
	must(t, err)
	link, err := svc.NewInviteLink(ctx, owner, e.BaseURL, account.InviteLinkInput{People: 2})
	must(t, err)
	_, err = svc.Invite(ctx, owner, account.InviteInput{Email: "second@example.org"})
	wantKind(t, err, kernel.KindForbidden, "email after three places")
	member, err := svc.JoinByLink(ctx, e.Store.Access(), strings.TrimPrefix(link.Link, e.BaseURL+"/signin/email#token="), "Bo")
	must(t, err)
	usage, err := svc.Usage(ctx, member)
	must(t, err)
	if usage.MaxArtifacts != 7 || usage.MaxBytes != 1000 {
		t.Fatalf("wrong default limits: %+v", usage)
	}
}

func TestComposedAccountName(t *testing.T) {
	e := testkit.New(t)
	_, _ = e.Public(t)
	a, err := e.Accounts.Create(ctx, account.NewAccount{Email: "lan@test.dev", Name: strings.Repeat("e\u0302\u0301", 80), Role: account.RoleMember})
	must(t, err)
	if a.Name != strings.Repeat("ế", 80) {
		t.Error("account name clipped before composition")
	}
}

func TestComposedReportTitle(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	alex, _ := e.Member(t, "alex@acme.dev", account.RoleMember)
	_, err := e.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportCopy, AccountID: alex, TargetRef: "c_1",
		Title: strings.Repeat("e\u0302\u0301", 200), Reason: "scam", Reporter: "Thu\u0309y"})
	must(t, err)
	list, err := e.Accounts.Reports(ctx, owner)
	must(t, err)
	if len(list.Reports) != 1 || list.Reports[0].Reporter != "Thủy" || list.Reports[0].Title != strings.Repeat("ế", 200) {
		t.Error("report name or title cut before composition")
	}
}

func TestInvitationNamesProfileAndServer(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	e.Handle(t, owner, "ana")
	name := "Ana Tran"
	_, err := e.Sharing.SetPeople(ctx, owner, sharing.PeopleInput{Name: &name})
	must(t, err)
	_, err = e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "new@example.com"})
	must(t, err)
	mail := e.Mail.Last()
	want := "Ana Tran (@ana) invited you to Cadenza on cadenza.test"
	if mail.Subject != want || !strings.Contains(mail.Text, want) {
		t.Fatalf("invitation: %q", mail.Subject)
	}
}

// A handle that a mail program would turn into a link stays out of the
// invitation: the name stands alone, or the verified address for both.
func TestInvitationLeavesOutAHandleThatReadsAsALink(t *testing.T) {
	for _, tc := range []struct{ handle, name, by string }{
		{"www.example.com", "Ana Tran", "Ana Tran"},
		{"evil.xn--p1ai", "Ana Tran", "Ana Tran"},
		{"www.example.com", "", ""},
		{"ana.tran", "", "@ana.tran"},
	} {
		t.Run(tc.handle+" "+tc.name, func(t *testing.T) {
			e := testkit.New(t)
			owner, _ := e.Public(t)
			e.Handle(t, owner, tc.handle)
			_, err := e.Sharing.SetPeople(ctx, owner, sharing.PeopleInput{Name: &tc.name})
			must(t, err)
			by := tc.by
			if by == "" {
				a, err := e.Accounts.Get(ctx, owner)
				must(t, err)
				by = a.Label()
			}
			_, err = e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "new@example.com"})
			must(t, err)
			mail := e.Mail.Last()
			if want := by + " invited you to Cadenza on cadenza.test"; mail.Subject != want || !strings.HasPrefix(mail.Text, want+". ") {
				t.Fatalf("invitation: %q, want %q\n%q", mail.Subject, want, mail.Text)
			}
		})
	}
}
