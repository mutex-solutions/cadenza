package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func tokenIn(t *testing.T, text string) string {
	t.Helper()
	_, rest, ok := strings.Cut(text, "/invites/"+sharingdomain.PrefixInvite)
	if !ok {
		t.Fatalf("no invite link in %q", text)
	}
	return sharingdomain.PrefixInvite + strings.Fields(rest)[0]
}

// Someone without an account gets an invite that never carries the title;
// signing up and collecting it makes a share request.
func TestInviteAndClaim(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "new@acme.dev")
	if sent.State != sharingdomain.CopyInvited {
		t.Fatalf("sent %+v", sent)
	}
	mail := f.Mail.Last()
	if !strings.Contains(mail.Text, "Sign up with this email to see it:") || !strings.Contains(mail.Text, "The invitation expires on "+f.Clock.Now().UTC().AddDate(0, 0, 14).Format("2 January 2006 UTC")+".") {
		t.Error("the copy invitation must name the sign-up email and expiry")
	}
	if mail.To != "new@acme.dev" || strings.Contains(mail.Text, "Plan") || !strings.Contains(mail.Text, "/invites/stop?token=") {
		t.Fatalf("invite mail %+v", mail)
	}
	token := tokenIn(t, mail.Text)
	dan, _ := f.Member(t, "new@acme.dev", account.RoleMember)
	got, err := f.Sharing.ClaimInvite(ctx, dan, token)
	must(t, err)
	if len(got.Items) != 1 || got.Items[0].State != sharingdomain.ShareRequest {
		t.Fatalf("claimed %+v", got)
	}
	_, err = f.Sharing.ClaimInvite(ctx, dan, token)
	wantKind(t, err, kernel.KindNotFound, "claiming twice")
}

// The invite opens with the server's words and the sender's handle. A name
// stored before names were checked takes one line below, and reads the same in
// the app.
func TestAnInviteNamesItsSenderByHandleFirst(t *testing.T) {
	f := setup(t)
	p, err := f.Store.Sharing().GetProfile(ctx, f.ana)
	must(t, err)
	p.Name = "Ana\r\n\r\nHello\u202e"
	must(t, f.Store.Sharing().SaveProfile(ctx, p))
	f.send(t, "new@acme.dev")
	mail := f.Mail.Last()
	first, rest, _ := strings.Cut(mail.Text, "\n")
	if !strings.HasPrefix(mail.Subject, "@ana on ") || first != mail.Subject+" on Cadenza." ||
		!strings.HasPrefix(rest, "Name on their profile: Ana Hello\n\nSign up") {
		t.Fatalf("invite mail %q\n%q", mail.Subject, mail.Text)
	}
	f.send(t, "@bao")
	if from := f.shared(t, f.bao)[0].From; from.Name != "Ana Hello" {
		t.Fatalf("the request is from %q", from.Name)
	}
}

// A name that a mail program would turn into a link stays out of the invite.
func TestAnInviteLeavesOutANameThatReadsAsALink(t *testing.T) {
	for name, shown := range map[string]bool{
		"Your account is locked: https://example.com/u": false,
		"Unlock at example.com/u":                       false,
		"www.example.com":                               false,
		"write to help@example":                         false,
		"Unlock at evile\u0301.com now":                 false, // the accent is its own character
		"Unlock at evil\u200d.com now":                  false, // a joiner nobody sees
		"Unlock at evil\u3002com now":                   false, // the full stop of Chinese and Japanese
		"Unlock at evil\uff0ecom now":                   false,
		"Unlock at evil\uff61com now":                   false,
		"Jose\u0301. R. Trần":                           true,
		"J. R. Trần":                                    true,
		"Ana (Acme Inc.)":                               true,
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			p, err := f.Store.Sharing().GetProfile(ctx, f.ana)
			must(t, err)
			p.Name = name
			must(t, f.Store.Sharing().SaveProfile(ctx, p))
			f.send(t, "new@acme.dev")
			mail := f.Mail.Last()
			if strings.Contains(mail.Subject, name) || strings.Contains(mail.Text, name) != shown {
				t.Fatalf("shown %v: %q\n%q", shown, mail.Subject, mail.Text)
			}
		})
	}
}

// So does a handle, in the email to somebody new and in the one to an account.
func TestAnEmailLeavesOutAHandleThatReadsAsALink(t *testing.T) {
	for handle, shown := range map[string]bool{"www.example.com": false, "help.example.com": false, "ana.tran": true} {
		t.Run(handle, func(t *testing.T) {
			f := setup(t)
			f.Member(t, "dan@acme.dev", account.RoleMember)
			f.Handle(t, f.ana, handle)
			who := "Someone on "
			if shown {
				who = "@" + handle + " on "
			}
			for _, to := range []string{"new@acme.dev", "dan@acme.dev"} {
				f.send(t, to)
				mail := f.Mail.Last()
				if mail.To != to || !strings.HasPrefix(mail.Subject, who) || strings.Contains(mail.Text, handle) != shown {
					t.Errorf("to %s: %q\n%q", to, mail.Subject, mail.Text)
				}
			}
		})
	}
}

// An account's email reaches it without a profile email set.
func TestSendToAnAccountsEmail(t *testing.T) {
	f := setup(t)
	dan, _ := f.Member(t, "dan@acme.dev", account.RoleMember)
	if s := f.send(t, "Dan@Acme.dev"); s.State != sharingdomain.CopyInvited {
		t.Fatalf("sent %+v", s)
	}
	if got := f.shared(t, dan); len(got) != 1 {
		t.Fatalf("dan's requests %+v", got)
	}
}

// "Stop all invites" closes open ones and adds the address to the list
// account invites use too.
func TestStopInvites(t *testing.T) {
	f := setup(t)
	f.send(t, "stop@acme.dev")
	token := tokenIn(t, f.Mail.Last().Text)
	must(t, f.Sharing.StopInvites(ctx, token))
	if stopped, err := f.Accounts.InvitesStopped(ctx, "stop@acme.dev"); err != nil || !stopped {
		t.Fatalf("stopped %v %v", stopped, err)
	}
	before := f.mails()
	if s := f.sendOf(t, f.publish(t, ""), "stop@acme.dev"); s.State != sharingdomain.CopyInvited || f.mails() != before {
		t.Fatalf("a stopped address got another invite: %+v", s)
	}
	_, err := f.Sharing.ClaimInvite(ctx, f.bao, token)
	wantKind(t, err, kernel.KindNotFound, "a stopped invite")
	wantKind(t, f.Sharing.StopInvites(ctx, "cz_in_bogus"), kernel.KindNotFound, "a made-up link")
}

// Invites per day and allowed domains are the server's rules.
func TestInviteRules(t *testing.T) {
	f := setup(t)
	for i := range sharingdomain.InvitesPerDay {
		f.send(t, "p"+string(rune('a'+i))+"@acme.dev")
	}
	_, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "late@acme.dev"})
	wantKind(t, err, kernel.KindForbidden, "one invite over the daily limit")
}

// A forwarded invite opens nothing for another account, nor for one that has
// not confirmed the address, and stays open for the right one. Invites from
// before v0.3.9 are for whoever has the link.
func TestAnInviteIsForItsAddressOnly(t *testing.T) {
	f := setup(t)
	f.send(t, "new@acme.dev")
	token := tokenIn(t, f.Mail.Last().Text)
	_, err := f.Sharing.ClaimInvite(ctx, f.chi, token)
	if !kernel.Is(err, kernel.KindForbidden) || !kernel.HasReason(err, kernel.ReasonOtherAddress) || len(f.shared(t, f.chi)) != 0 {
		t.Fatalf("another account: %v", err)
	}
	must(t, f.Signin.SetEmail(ctx, f.chi, "new@acme.dev"))
	if a, err := f.Accounts.Get(ctx, f.chi); err != nil || a.PendingEmail != "new@acme.dev" {
		t.Fatalf("the address waits to be confirmed: %+v %v", a, err)
	}
	if _, err = f.Sharing.ClaimInvite(ctx, f.chi, token); !kernel.HasReason(err, kernel.ReasonOtherAddress) {
		t.Fatalf("an account that has not confirmed the address: %v", err)
	}
	dan, _ := f.Member(t, "new@acme.dev", account.RoleMember)
	_, err = f.Sharing.ClaimInvite(ctx, dan, token)
	must(t, err)
	if got := f.shared(t, dan); len(got) != 1 {
		t.Fatalf("the right account: %+v", got)
	}

	c, err := f.Sharing.Send(ctx, f.ana, f.publish(t, ""), sharing.SendInput{To: "old@acme.dev"})
	must(t, err)
	sent, err := f.Store.Sharing().GetSent(ctx, f.ana, c.ID)
	must(t, err)
	inv, secret := sharingdomain.NewInvite(f.ana, "old@acme.dev", sent.CopyID, f.Clock.Now())
	inv.EmailOnly = false
	must(t, f.Store.Sharing().CreateShareInvite(ctx, inv))
	_, err = f.Sharing.ClaimInvite(ctx, f.chi, secret)
	must(t, err)
	if got := f.shared(t, f.chi); len(got) != 1 {
		t.Errorf("an invite from before: %+v", got)
	}
}
