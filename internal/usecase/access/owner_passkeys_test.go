package access_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

func ownerPasskeys(t *testing.T, e *signinEnv) int {
	t.Helper()
	l, err := e.sg.Passkeys(ctx, e.owner.Owner)
	must(t, err)
	return len(l.Passkeys)
}

// An owner made with a password has it back alone once the lost passkeys are
// gone, and the security log says where they were removed.
func TestRemovingLostPasskeysLetsThePasswordOwnerIn(t *testing.T) {
	e := newSigninEnv(t)
	e.addPasskey(t)
	if _, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery"); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("password alone beside a passkey: %v", err)
	}
	got, err := e.sg.RemoveOwnerPasskeys(ctx)
	must(t, err)
	if want := (access.OwnerPasskeysRemoved{Removed: 1, Password: true, SignedOut: true, CanAddPasskey: true}); got != want {
		t.Fatalf("removed %+v, want %+v", got, want)
	}
	if g, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery"); err != nil || g.Token == "" {
		t.Fatalf("the owner is still locked out: %v", err)
	}
	log, err := e.sg.SecurityLog(ctx, e.owner.Owner)
	must(t, err)
	found := false
	for _, l := range log.Entries {
		found = found || l.Kind == access.LogPasskeyRemoved && strings.Contains(l.Detail, "command line")
	}
	if !found {
		t.Fatalf("not in the security log: %+v", log.Entries)
	}
	if got, err = e.sg.RemoveOwnerPasskeys(ctx); err != nil || got.Removed != 0 || !got.Password {
		t.Fatalf("again: %+v, %v", got, err)
	}
}

// An owner made by email needs the emailed code: it is turned on when it was
// off, and the other sign-in settings stay.
func TestRemovingLostPasskeysTurnsTheEmailCodeOnWhenItIsTheOnlyWay(t *testing.T) {
	e := emailOwnerEnv(t)
	e.addPasskey(t)
	st, err := e.sg.Settings(ctx)
	must(t, err)
	st.EmailLink, st.Password = false, true
	_, err = e.sg.SetSettings(ctx, e.owner, st)
	must(t, err)

	got, err := e.sg.RemoveOwnerPasskeys(ctx)
	must(t, err)
	if want := (access.OwnerPasskeysRemoved{Removed: 1, Email: ownerAddr, EmailCodeTurnedOn: true, SignedOut: true, CanAddPasskey: true}); got != want {
		t.Fatalf("removed %+v, want %+v", got, want)
	}
	if st, err = e.sg.Settings(ctx); err != nil || !st.EmailLink || !st.Passkey || !st.Password {
		t.Fatalf("settings after: %+v, %v", st, err)
	}
	must(t, emailLink(e.sg, browser(), ownerAddr))
	if sent := e.SigninMail.Sent(); len(sent) == 0 || sent[len(sent)-1].To != ownerAddr {
		t.Fatalf("no code for the owner: %+v", sent)
	}
	if got, err = e.sg.RemoveOwnerPasskeys(ctx); err != nil || got.EmailCodeTurnedOn {
		t.Fatalf("with the code already on: %+v, %v", got, err)
	}
}

// Where no code can be sent, removing the passkeys would lock the owner out
// for good, so nothing is removed.
func TestRemovingPasskeysNeverLeavesTheOwnerWithoutAWayIn(t *testing.T) {
	e := emailOwnerEnv(t)
	e.addPasskey(t)
	e.SigninMail.Off = true
	_, err := e.sg.RemoveOwnerPasskeys(ctx)
	wantKind(t, err, kernel.KindConflict)
	if n := ownerPasskeys(t, e); n != 1 {
		t.Fatalf("%d passkeys left, want 1", n)
	}
	if n := signedIn(t, e); n != 1 {
		t.Fatalf("signed in on %d devices, want still 1", n)
	}
}

func signedIn(t *testing.T, e *signinEnv) int {
	t.Helper()
	l, err := e.sg.Devices(ctx, e.owner)
	must(t, err)
	return len(l.Devices)
}

// Whoever has the lost passkey may be signed in with it, so the owner is
// signed out everywhere, and the security log says from where.
func TestRemovingLostPasskeysSignsTheOwnerOutEverywhere(t *testing.T) {
	e := newSigninEnv(t)
	e.addPasskey(t)
	if n := signedIn(t, e); n != 1 {
		t.Fatalf("signed in on %d devices before, want 1", n)
	}
	_, err := e.sg.RemoveOwnerPasskeys(ctx)
	must(t, err)
	if n := signedIn(t, e); n != 0 {
		t.Fatalf("still signed in on %d devices", n)
	}
	log, err := e.sg.SecurityLog(ctx, e.owner.Owner)
	must(t, err)
	if !slices.ContainsFunc(log.Entries, func(l access.SecurityEntryView) bool {
		return l.Kind == access.LogDeviceEnded && strings.Contains(l.Detail, "command line")
	}) {
		t.Fatalf("not in the security log: %+v", log.Entries)
	}
	if got, err := e.sg.RemoveOwnerPasskeys(ctx); err != nil || got.SignedOut {
		t.Fatalf("again, signed in nowhere: %+v, %v", got, err)
	}
}

// With company sign-in only, the owner's own ways in are behind one more
// step, and the app offers no new passkey.
func TestRemovingLostPasskeysSaysWhatTheSigninPageOffers(t *testing.T) {
	e := newSigninEnv(t)
	sso := access.SSOSettingsView{On: true, Only: true, Issuer: "https://id.acme.dev", ClientID: "c", ClientSecret: "s"}
	_, err := e.sg.ChangeSettings(ctx, e.owner, access.SigninSettingsChange{SSO: &sso})
	must(t, err)
	if got, err := e.sg.RemoveOwnerPasskeys(ctx); err != nil || !got.BehindSSO || got.CanAddPasskey {
		t.Fatalf("company sign-in only: %+v, %v", got, err)
	}
	off := false
	_, err = e.sg.ChangeSettings(ctx, e.owner, access.SigninSettingsChange{SSO: &access.SSOSettingsView{}, Passkey: &off})
	must(t, err)
	if got, err := e.sg.RemoveOwnerPasskeys(ctx); err != nil || got.BehindSSO || got.CanAddPasskey {
		t.Fatalf("passkeys off: %+v, %v", got, err)
	}
}
