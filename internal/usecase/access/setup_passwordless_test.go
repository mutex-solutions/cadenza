package access_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// SetupOwner makes the owner once, with the address and no password; a
// password setup after it is refused too.
func TestSetupOwnerStoresNoPassword(t *testing.T) {
	e, _ := ownerSetupEnv(t)
	if err := e.Access.SetupOwner(ctx, ""); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("no address: %v", err)
	}
	if err := e.Access.SetupOwner(ctx, ownerAddr); err != nil {
		t.Fatal(err)
	}
	if err := e.Access.SetupOwner(ctx, ownerAddr); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("second setup: %v", err)
	}
	if err := e.Access.Setup(ctx, "correct horse battery"); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("password setup after: %v", err)
	}
	o, err := e.Store.Access().GetOwner(ctx)
	if err != nil || o.PasswordHash != "" {
		t.Fatalf("owner = %+v, %v", o, err)
	}
}

// passwordlessOwner makes the owner of a Public server by email, with no
// password, and signs the browser in.
func passwordlessOwner(t *testing.T) (*testkit.Env, *access.Signin, *accessdomain.Principal) {
	t.Helper()
	e, sg := ownerEmailEnv(t, nil)
	if err := e.Access.SetupOwner(ctx, ownerAddr); err != nil {
		t.Fatal(err)
	}
	g, _, err := sg.SetupSession(ctx, browser())
	if err != nil {
		t.Fatal(err)
	}
	if g.Device.Method != access.MethodEmail || !g.NeedsPasskey {
		t.Fatalf("setup session: method %q, needs passkey %v", g.Device.Method, g.NeedsPasskey)
	}
	p, err := e.Access.Authenticate(ctx, g.Token)
	if err != nil {
		t.Fatal(err)
	}
	return e, sg, p
}

// The sign-in page offers no password to the owner set up by email, even
// while it has no passkey; the settings say it has none, even with passwords
// turned on, and a password never signs it in.
func TestPasswordlessOwnerIsNotOfferedAPassword(t *testing.T) {
	_, sg, p := passwordlessOwner(t)
	m, err := sg.Methods(ctx, browser())
	if err != nil || m.Password || !m.EmailLink {
		t.Fatalf("methods = %+v, %v", m, err)
	}
	// Passwords off and an owner with no password: no password anywhere.
	st, err := sg.Settings(ctx)
	if err != nil || st.OwnerPassword || st.OwnerPasswordOnly || st.Password || !st.Passkey || !st.EmailLink {
		t.Fatalf("settings = %+v, %v", st, err)
	}
	st.Password = true
	if st, err = sg.SetSettings(ctx, p, st); err != nil || st.OwnerPassword || !st.Password {
		t.Fatalf("settings with passwords on = %+v, %v", st, err)
	}
	for _, pw := range []string{"", "correct horse battery"} {
		if _, _, err := sg.PasswordLogin(ctx, browser(), pw); !kernel.Is(err, kernel.KindUnauthorized) {
			t.Fatalf("password %q: %v", pw, err)
		}
	}
}

// The owner set up by email signs in again with an emailed link.
func TestPasswordlessOwnerSignsInByEmail(t *testing.T) {
	e, sg, p := passwordlessOwner(t)
	if err := emailLink(sg, browser(), ownerAddr); err != nil {
		t.Fatal(err)
	}
	g, err := sg.EmailLinkFinish(ctx, browser(), mailToken(t, e.SigninMail, access.EmailLinkPath))
	if err != nil || g.Device.Account != p.Owner {
		t.Fatalf("email link sign-in: %v", err)
	}
}

// A server without CADENZA_OWNER_EMAIL keeps the password setup: the owner
// has a password, the settings say so, and it signs in with it.
func TestTokenSetupKeepsThePassword(t *testing.T) {
	e := testkit.New(t)
	if err := e.Access.Setup(ctx, "short"); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("weak password: %v", err)
	}
	if err := e.Access.Setup(ctx, "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	g, _, err := e.Signin.SetupSession(ctx, browser())
	if err != nil || g.Device.Method != access.MethodPassword {
		t.Fatalf("setup session: %+v, %v", g.Device, err)
	}
	m, err := e.Signin.Methods(ctx, browser())
	if err != nil || !m.Password {
		t.Fatalf("methods = %+v, %v", m, err)
	}
	if st, err := e.Signin.Settings(ctx); err != nil || !st.OwnerPassword || !st.OwnerPasswordOnly || st.Password {
		t.Fatalf("settings = %+v, %v", st, err)
	}
	if _, _, err := e.Signin.PasswordLogin(ctx, browser(), "correct horse battery"); err != nil {
		t.Fatal(err)
	}
}
