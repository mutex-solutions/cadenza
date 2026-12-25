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

// An account's email reaches it without a profile email set.
func TestSendToAnAccountsEmail(t *testing.T) {
	f := setup(t)
	dan, _ := f.Member(t, "dan@acme.dev", account.RoleMember)
	if s := f.send(t, "Dan@Acme.dev"); s.State != sharingdomain.CopyPending {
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
	before := len(f.Mail.Sent)
	if s := f.sendOf(t, f.publish(t, ""), "stop@acme.dev"); s.State != sharingdomain.CopySent || len(f.Mail.Sent) != before {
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
