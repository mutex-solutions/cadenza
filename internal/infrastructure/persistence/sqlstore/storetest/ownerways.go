package storetest

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

const (
	ourIssuer   = "https://id.acme.dev"
	otherIssuer = "https://id.other.dev"
	noWayLeft   = "Add a passkey or a password first."
)

// A server opened by a name has passkeys, and every one here has company SSO.
type namedServer struct{ access.Passkeys }
type someSSO struct{ access.SSO }

// switchedMail is a mail server that is set up or not.
type switchedMail bool

func (m switchedMail) Configured() bool                      { return bool(m) }
func (switchedMail) Send(context.Context, access.Mail) error { return nil }

// waysCase is a server, what its owner has, the settings and one change.
type waysCase struct {
	name                 string
	named, mail, passkey bool
	local                bool
	now                  access.Settings
	change               access.SigninSettingsChange
	refused              bool
}

// waysServer is a server whose owner and admin change how people sign in.
type waysServer struct {
	store        Store
	owner, admin *accessdomain.Principal
}

func newWaysServer(t *testing.T, s Store, password bool) waysServer {
	t.Helper()
	svc := access.NewService(s.Access(), kernel.NewFakeClock(t0), eventlog.NewBus(0))
	if password {
		must(t, svc.Setup(ctx, "correct horse battery"))
	} else {
		must(t, svc.SetupOwner(ctx, "owner@example.com"))
	}
	o, err := s.Access().GetOwner(ctx)
	must(t, err)
	must(t, s.Access().LinkSSO(ctx, ourIssuer, "owner", o.ID, t0))
	must(t, s.Access().CreateSigninAccount(ctx, &access.Account{ID: "o_admin", Email: "admin@example.com", Role: access.AccountAdmin, CreatedAt: t0}))
	return waysServer{store: s, owner: &accessdomain.Principal{Owner: o.ID, Role: accessdomain.RoleOwner},
		admin: &accessdomain.Principal{Owner: "o_admin", Role: accessdomain.RoleAdmin}}
}

// signin is the server as c describes it, with what its owner has stored.
func (w waysServer) signin(t *testing.T, c waysCase) *access.Signin {
	t.Helper()
	a := w.store.Access()
	_, err := a.DeletePasskey(ctx, w.owner.Owner, []byte{1})
	must(t, err)
	if c.passkey {
		must(t, a.CreatePasskey(ctx, &access.Passkey{ID: []byte{1}, Account: w.owner.Owner, PublicKey: []byte{9}, AAGUID: make([]byte, 16),
			CreatedAt: t0, LastUsedAt: t0}))
	}
	d := access.SigninDeps{Store: a, Clock: kernel.NewFakeClock(t0), Pub: eventlog.NewBus(0), Mailer: switchedMail(c.mail), SSO: someSSO{},
		Local: func() bool { return c.local }}
	if c.named {
		d.Passkeys = namedServer{}
	}
	sg := access.NewSignin(d)
	raw, err := json.Marshal(c.now)
	must(t, err)
	must(t, a.SaveSigninSettings(ctx, raw, t0))
	return sg
}

// companyAt is company SSO at issuer: the owner is connected at ourIssuer only.
func companyAt(issuer string, only bool) access.SSOSettings {
	return access.SSOSettings{On: true, Only: only, Name: "Acme", Issuer: issuer, ClientID: "c", Secret: "s"}
}

func companyChange(on bool, issuer string, only bool) access.SigninSettingsChange {
	return access.SigninSettingsChange{SSO: &access.SSOSettingsView{On: on, Only: only, Name: "Acme", Issuer: issuer, ClientID: "c", ClientSecret: "s"}}
}

// testEmailOwnerKeepsAWayIn: nobody switches off the last way of signing in
// that works for an owner who was set up by email.
func testEmailOwnerKeepsAWayIn(t *testing.T, s Store) {
	t.Helper()
	on, off := true, false
	noEmail, noPasskey := access.SigninSettingsChange{EmailLink: &off}, access.SigninSettingsChange{Passkey: &off}
	both := access.DefaultSettings()
	with := func(passkey, email bool, sso access.SSOSettings) access.Settings {
		return access.Settings{Passkey: passkey, EmailLink: email, SSO: sso}
	}
	none := access.SSOSettings{}
	w := newWaysServer(t, s, false)
	w.check(t, []waysCase{
		{name: "IP: email off", mail: true, now: both, change: noEmail, refused: true},
		{name: "IP: email off beside a passkey from when it had a name", mail: true, passkey: true, now: both, change: noEmail, refused: true},
		{name: "IP: passkeys off", mail: true, now: both, change: noPasskey},
		{name: "IP: email off, connected to the company", mail: true, now: with(true, true, companyAt(ourIssuer, false)), change: noEmail},
		{name: "IP: email off, not connected", mail: true, now: with(true, true, companyAt(otherIssuer, false)), change: noEmail, refused: true},
		{name: "name: email off without a passkey", named: true, mail: true, now: both, change: noEmail, refused: true},
		{name: "name: email off with a passkey", named: true, mail: true, passkey: true, now: both, change: noEmail},
		{name: "name: passkeys off, email can't be sent", named: true, passkey: true, now: both, change: noPasskey, refused: true},
		{name: "name: passkeys off, email on", named: true, mail: true, passkey: true, now: both, change: noPasskey},
		{name: "name: a password is no way in by itself", named: true, mail: true, now: access.Settings{Passkey: true, EmailLink: true, Password: true}, change: noEmail, refused: true},
		{name: "company off, the only way", now: with(true, true, companyAt(ourIssuer, false)), change: companyChange(false, ourIssuer, false), refused: true},
		{name: "another company, the only way", now: with(true, true, companyAt(ourIssuer, false)), change: companyChange(true, otherIssuer, false), refused: true},
		{name: "company off, email on", mail: true, now: with(true, true, companyAt(ourIssuer, false)), change: companyChange(false, ourIssuer, false)},
		{name: "SSO only, no other way", now: with(true, true, companyAt(ourIssuer, false)), change: companyChange(true, ourIssuer, true), refused: true},
		{name: "SSO only, email works", mail: true, now: both, change: companyChange(true, otherIssuer, true)},
		{name: "SSO only, a passkey works", named: true, passkey: true, now: both, change: companyChange(true, otherIssuer, true)},
		{name: "SSO only keeps the owner's email though it is off", named: true, mail: true, passkey: true, now: with(true, false, none), change: companyChange(true, otherIssuer, true)},
		{name: "SSO only off, email off", mail: true, now: with(true, false, companyAt(otherIssuer, true)), change: companyChange(true, otherIssuer, false), refused: true},
		{name: "SSO only already, another name", now: with(true, true, companyAt(ourIssuer, true)), change: companyChange(true, ourIssuer, true)},
		{name: "no way before: passwords on", now: both, change: access.SigninSettingsChange{Password: &on}},
		{name: "no way before: email off", now: both, change: noEmail},
		{name: "no way before: email on", mail: true, now: with(true, false, none), change: access.SigninSettingsChange{EmailLink: &on}},
		{name: "Local: email off", mail: true, local: true, now: both, change: noEmail},
	})
}

// testPasswordOwnerKeepsAWayIn: the password of an owner who was set up with
// one works alone until there is a passkey, whatever is switched on.
func testPasswordOwnerKeepsAWayIn(t *testing.T, s Store) {
	t.Helper()
	off := false
	noEmail, noPasskey := access.SigninSettingsChange{EmailLink: &off}, access.SigninSettingsChange{Passkey: &off}
	w := newWaysServer(t, s, true)
	w.check(t, []waysCase{
		{name: "IP: email off", mail: true, now: access.DefaultSettings(), change: noEmail},
		{name: "name: email off", named: true, mail: true, now: access.DefaultSettings(), change: noEmail},
		{name: "SSO only", now: access.DefaultSettings(), change: companyChange(true, otherIssuer, true)},
		{name: "passkeys off beside a passkey: the password needs it, and no email is confirmed", named: true, mail: true, passkey: true,
			now: access.Settings{Passkey: true, EmailLink: true, Password: true}, change: noPasskey, refused: true},
		{name: "email off beside a passkey", named: true, mail: true, passkey: true, now: access.DefaultSettings(), change: noEmail},
	})
}

// check makes each change as the owner and as another admin.
func (w waysServer) check(t *testing.T, cases []waysCase) {
	t.Helper()
	for _, c := range cases {
		for who, p := range map[string]*accessdomain.Principal{"owner": w.owner, "admin": w.admin} {
			t.Run(c.name+"/"+who, func(t *testing.T) {
				sg := w.signin(t, c)
				before, err := sg.Settings(ctx)
				must(t, err)
				_, err = sg.ChangeSettings(ctx, p, c.change)
				if !c.refused {
					must(t, err)
					return
				}
				wantNoWayLeft(t, err)
				if after, err := sg.Settings(ctx); err != nil || after.Passkey != before.Passkey || after.EmailLink != before.EmailLink ||
					after.SSO.On != before.SSO.On || after.SSO.Only != before.SSO.Only || after.SSO.Issuer != before.SSO.Issuer {
					t.Fatalf("a refused change was saved: %+v, %v", after, err)
				}
			})
		}
	}
}

func wantNoWayLeft(t *testing.T, err error) {
	t.Helper()
	if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), noWayLeft) {
		t.Fatalf("got %v, want %q", err, noWayLeft)
	}
}

// testLastWaysAtOnce: of two changes that each take one of the owner's last
// two ways, made at the same moment, one is refused.
func testLastWaysAtOnce(t *testing.T, s Store) {
	t.Helper()
	off := false
	w := newWaysServer(t, s, false)
	c := waysCase{named: true, mail: true, passkey: true, now: access.Settings{Passkey: true, EmailLink: true, SSO: companyAt(otherIssuer, false)}}
	for name, second := range map[string]func(*access.Signin) error{
		"two admins": func(sg *access.Signin) error {
			_, err := sg.ChangeSettings(ctx, w.owner, access.SigninSettingsChange{Passkey: &off})
			return err
		},
		"an admin and the owner's passkey": func(sg *access.Signin) error { return sg.RemovePasskey(ctx, w.owner.Owner, "AQ") },
	} {
		t.Run(name, func(t *testing.T) {
			for range 5 {
				sg, errs := w.signin(t, c), make([]error, 2)
				concurrently(2, func(i int) {
					if i == 0 {
						_, errs[0] = sg.ChangeSettings(ctx, w.admin, access.SigninSettingsChange{EmailLink: &off})
						return
					}
					errs[1] = second(sg)
				})
				if errs[0] == nil {
					errs[0], errs[1] = errs[1], errs[0]
				}
				must(t, errs[1])
				wantNoWayLeft(t, errs[0])
			}
		})
	}
}

// testLastPasskeyStays: the owner's last passkey goes only while another way
// in works; a member's always does.
func testLastPasskeyStays(t *testing.T, s Store) {
	t.Helper()
	w := newWaysServer(t, s, false)
	emailOff := access.Settings{Passkey: true}
	for _, c := range []waysCase{
		{name: "nothing else works", named: true, mail: true, passkey: true, now: emailOff, refused: true},
		{name: "email works", named: true, mail: true, passkey: true, now: access.DefaultSettings()},
		{name: "no way before", mail: true, passkey: true, now: emailOff},
		{name: "Local", named: true, mail: true, passkey: true, local: true, now: emailOff},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := w.signin(t, c).RemovePasskey(ctx, w.owner.Owner, "AQ")
			left, listErr := s.Access().ListPasskeys(ctx, w.owner.Owner)
			must(t, listErr)
			if c.refused {
				wantNoWayLeft(t, err)
			} else {
				must(t, err)
			}
			if (len(left) == 1) != c.refused {
				t.Fatalf("%d passkeys left", len(left))
			}
		})
	}
	sg := w.signin(t, waysCase{named: true, now: emailOff})
	must(t, s.Access().CreatePasskey(ctx, &access.Passkey{ID: []byte{2}, Account: w.admin.Owner, PublicKey: []byte{9}, AAGUID: make([]byte, 16),
		CreatedAt: t0, LastUsedAt: t0}))
	must(t, sg.RemovePasskey(ctx, w.admin.Owner, "Ag"))
}
