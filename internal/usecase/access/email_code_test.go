package access_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

const (
	codeAddr    = "me@example.com"
	appKey      = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	otherAppKey = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// codeEnv is a signed-in owner whose verified address is codeAddr.
func codeEnv(t *testing.T) *signinEnv {
	t.Helper()
	e := newSigninEnv(t)
	must(t, e.sg.SetEmail(ctx, e.owner.Owner, codeAddr))
	must(t, e.sg.VerifyEmail(ctx, e.owner.Owner, verifyToken(t, e.SigninMail)))
	return e
}

// ask asks for a browser's sign-in code and returns the attempt and code.
func (e *signinEnv) ask(t *testing.T, c access.Client) (string, string) {
	t.Helper()
	s, err := e.sg.EmailLink(ctx, c, codeAddr, "")
	must(t, err)
	return s.Attempt, mailCode(t, e.SigninMail)
}

// otherCode is a well-formed code that is not code.
func otherCode(code string) string {
	if code == "000000" {
		return "111111"
	}
	return "000000"
}

// The email has the code and the link; the code signs the browser that
// asked in, once, and uses up the link too.
func TestEmailCodeSignsIn(t *testing.T) {
	e := codeEnv(t)
	attempt, code := e.ask(t, browser())
	mail := e.SigninMail.Sent()[len(e.SigninMail.Sent())-1]
	if !strings.Contains(mail.Text, access.EmailLinkPath+"#token=") || !strings.Contains(mail.Text, "10 minutes") ||
		!strings.Contains(mail.Text, "If it wasn't you, ignore this email") {
		t.Fatalf("email = %q", mail.Text)
	}
	link := linkToken(t, e.SigninMail)
	beforeMail := len(e.SigninMail.Sent())
	g, err := e.sg.EmailCodeSignin(ctx, browser(), attempt, code[:3]+" "+code[3:])
	wantNoDeviceNotice(t, e.SigninMail, beforeMail)
	if err != nil || g.Device.Method != access.MethodEmail || g.Device.Account != e.owner.Owner {
		t.Fatalf("code sign-in: %+v %v", g, err)
	}
	_, err = e.sg.EmailCodeSignin(ctx, browser(), attempt, code)
	wantKind(t, err, kernel.KindUnauthorized)
	_, err = e.sg.EmailLinkFinish(ctx, browser(), link)
	wantKind(t, err, kernel.KindUnauthorized)
}

// The link uses up the code too.
func TestEmailLinkEndsTheCode(t *testing.T) {
	e := codeEnv(t)
	attempt, code := e.ask(t, browser())
	if _, err := e.sg.EmailLinkFinish(ctx, browser(), linkToken(t, e.SigninMail)); err != nil {
		t.Fatal(err)
	}
	_, err := e.sg.EmailCodeSignin(ctx, browser(), attempt, code)
	wantKind(t, err, kernel.KindUnauthorized)
}

// The code works only with its own attempt, in the browser that asked,
// for 10 minutes; a newer email ends the older code.
func TestEmailCodeIsBoundShortLivedAndReplaced(t *testing.T) {
	e := codeEnv(t)
	attempt, code := e.ask(t, browser())
	_, err := e.sg.EmailCodeSignin(ctx, browser(), "not-the-attempt", code)
	wantKind(t, err, kernel.KindUnauthorized)
	other := browser()
	other.Binding = "cookie-2"
	_, err = e.sg.EmailCodeSignin(ctx, other, attempt, code)
	wantKind(t, err, kernel.KindUnauthorized)
	_, err = e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantEmailCode, Attempt: attempt, Code: code, AppKey: appKey})
	wantKind(t, err, kernel.KindUnauthorized)

	newer, newCode := e.ask(t, browser())
	_, err = e.sg.EmailCodeSignin(ctx, browser(), attempt, code)
	wantKind(t, err, kernel.KindUnauthorized)

	e.Clock.Advance(access.EmailLinkTTL)
	_, err = e.sg.EmailCodeSignin(ctx, browser(), newer, newCode)
	wantKind(t, err, kernel.KindUnauthorized)
}

// Five wrong codes end the attempt: the right code and the link fail after
// it, and the security log has the failures and the lockout, never a code.
func TestEmailCodeLocksAfterFiveWrongCodes(t *testing.T) {
	e := codeEnv(t)
	attempt, code := e.ask(t, browser())
	link := linkToken(t, e.SigninMail)
	for i := range access.EmailCodeTries {
		_, err := e.sg.EmailCodeSignin(ctx, browser(), attempt, otherCode(code))
		wantKind(t, err, kernel.KindUnauthorized)
		if i == access.EmailCodeTries-1 && !strings.Contains(err.Error(), "tried too often") {
			t.Fatalf("the last wrong code: %v", err)
		}
	}
	_, err := e.sg.EmailCodeSignin(ctx, browser(), attempt, code)
	wantKind(t, err, kernel.KindUnauthorized)
	_, err = e.sg.EmailLinkFinish(ctx, browser(), link)
	wantKind(t, err, kernel.KindUnauthorized)
	log, err := e.sg.SecurityLog(ctx, e.owner.Owner)
	must(t, err)
	counts := map[string]int{}
	for _, l := range log.Entries {
		counts[l.Kind]++
		if strings.Contains(l.Detail, code) || strings.Contains(l.Detail, otherCode(code)) {
			t.Fatalf("a code reached the security log: %+v", l)
		}
	}
	if counts[access.LogEmailCodeSent] != 1 || counts[access.LogSigninFailed] != access.EmailCodeTries || counts[access.LogEmailCodeLocked] != 1 {
		t.Fatalf("security log = %v", counts)
	}
}

// Something that is not a 6-digit code is refused before it is checked, so
// it uses up no try.
func TestEmailCodeTypoUsesNoTry(t *testing.T) {
	e := codeEnv(t)
	attempt, code := e.ask(t, browser())
	for _, typo := range []string{"", "12345", "1234567", "12a456", code + "0"} {
		for range access.EmailCodeTries {
			_, err := e.sg.EmailCodeSignin(ctx, browser(), attempt, typo)
			wantKind(t, err, kernel.KindInvalid)
		}
	}
	if _, err := e.sg.EmailCodeSignin(ctx, browser(), attempt, code[:3]+"-"+code[3:]); err != nil {
		t.Fatal(err)
	}
}

// An unknown address gets the same answer and no email; no code works for
// its attempt. Both kinds of address share the per-address limits.
func TestEmailCodeNeverSaysWhetherAnAccountExists(t *testing.T) {
	e := codeEnv(t)
	before := len(e.SigninMail.Sent())
	unknown, err := e.sg.EmailLink(ctx, browser(), "nobody@example.com", "")
	must(t, err)
	known, err := e.sg.EmailLink(ctx, browser(), codeAddr, "")
	must(t, err)
	if len(unknown.Attempt) != len(known.Attempt) || unknown.Expires != known.Expires || unknown.ResendIn != known.ResendIn {
		t.Fatalf("answers differ: %+v %+v", unknown, known)
	}
	if n := len(e.SigninMail.Sent()) - before; n != 1 {
		t.Fatalf("sent %d emails, want only the known address's", n)
	}
	code := mailCode(t, e.SigninMail)
	for _, c := range []string{code, otherCode(code)} {
		_, err := e.sg.EmailCodeSignin(ctx, browser(), unknown.Attempt, c)
		wantKind(t, err, kernel.KindUnauthorized)
	}
	for _, addr := range []string{"nobody@example.com", codeAddr} {
		for range 2 {
			_, err = e.sg.EmailLink(ctx, browser(), addr, "")
			must(t, err)
		}
		_, err = e.sg.EmailLink(ctx, browser(), addr, "")
		wantKind(t, err, kernel.KindRateLimited)
	}
}

// The phone app asks with its own key: the email has the code only, and
// the code, with the app's attempt and key, gets the app its tokens.
func TestEmailCodeSignsInAnApp(t *testing.T) {
	e := codeEnv(t)
	app := access.Client{IP: "203.0.113.9", UserAgent: "Cadenza/1.0"}
	_, err := e.sg.EmailLink(ctx, app, codeAddr, "short")
	wantKind(t, err, kernel.KindInvalid)
	s, err := e.sg.EmailLink(ctx, app, codeAddr, appKey)
	must(t, err)
	mail := e.SigninMail.Sent()[len(e.SigninMail.Sent())-1]
	if strings.Contains(mail.Text, "#token=") {
		t.Fatalf("an app's email has a link: %q", mail.Text)
	}
	code := mailCode(t, e.SigninMail)
	_, err = e.sg.EmailCodeSignin(ctx, browser(), s.Attempt, code)
	wantKind(t, err, kernel.KindUnauthorized)
	_, err = e.sg.AppToken(ctx, app, access.AppTokenInput{Grant: access.GrantEmailCode, Attempt: s.Attempt, Code: code, AppKey: otherAppKey})
	wantKind(t, err, kernel.KindUnauthorized)
	s, err = e.sg.EmailLink(ctx, app, codeAddr, appKey)
	must(t, err)
	beforeMail := len(e.SigninMail.Sent())
	out, err := e.sg.AppToken(ctx, app, access.AppTokenInput{Grant: access.GrantEmailCode, Attempt: s.Attempt,
		Code: mailCode(t, e.SigninMail), DeviceName: "Pixel", AppKey: appKey})
	wantNoDeviceNotice(t, e.SigninMail, beforeMail)
	if err != nil || out.AccessToken == "" || out.RefreshToken == "" {
		t.Fatalf("app token: %+v %v", out, err)
	}
	if p := e.auth(t, out.AccessToken); p.Owner != e.owner.Owner {
		t.Fatalf("the app signed in as %s", p.Owner)
	}
}

// Owner setup by code: the code proves the configured address once.
func TestSetupByEmailCode(t *testing.T) {
	e, sg := ownerSetupEnv(t)
	s, err := sg.SetupEmailLink(ctx, browser(), ownerAddr)
	must(t, err)
	code := mailCode(t, e.SigninMail)
	if mail := e.SigninMail.Sent()[0].Text; !strings.Contains(mail, access.SetupEmailPath+"#token=") || !strings.Contains(mail, "finish setting up") {
		t.Fatalf("setup email = %q", mail)
	}
	_, err = sg.TakeSetupCode(ctx, browser(), "", code)
	wantKind(t, err, kernel.KindForbidden)
	email, err := sg.TakeSetupCode(ctx, browser(), s.Attempt, code)
	if err != nil || email != ownerAddr {
		t.Fatalf("take = %q %v", email, err)
	}
	_, err = sg.TakeSetupEmail(ctx, browser(), mailToken(t, e.SigninMail, access.SetupEmailPath))
	wantKind(t, err, kernel.KindUnauthorized)
	must(t, e.Access.SetupOwner(ctx, email))
	ownerHasAddress(t, e, sg)
}

// The sweep deletes used and expired attempts.
func TestCleanStepsDeletesOldEmailCodes(t *testing.T) {
	e := codeEnv(t)
	attempt, code := e.ask(t, browser())
	if _, err := e.sg.EmailCodeSignin(ctx, browser(), attempt, code); err != nil {
		t.Fatal(err)
	}
	e.ask(t, browser())
	n, err := e.sg.CleanSteps(ctx)
	if err != nil || n < 1 {
		t.Fatalf("cleaned %d, %v", n, err)
	}
	e.Clock.Advance(access.EmailLinkTTL)
	if n, err := e.sg.CleanSteps(ctx); err != nil || n < 1 {
		t.Fatalf("cleaned %d after expiry, %v", n, err)
	}
}

// An app that a browser hands its sign-in to is told of by email, however the
// browser signed in.
func TestHandedOffAppIsToldByEmail(t *testing.T) {
	e := codeEnv(t)
	attempt, code := e.ask(t, browser())
	g, err := e.sg.EmailCodeSignin(ctx, browser(), attempt, code)
	must(t, err)
	e.owner = e.auth(t, g.Token)
	before := len(e.SigninMail.Sent())
	appSignIn(t, e)
	sent := e.SigninMail.Sent()[before:]
	if len(sent) != 1 || sent[0].To != codeAddr || !strings.HasPrefix(sent[0].Text, "Pixel 9 was signed in to your Cadenza account") {
		t.Fatalf("emails after the handoff: %+v", sent)
	}
}
