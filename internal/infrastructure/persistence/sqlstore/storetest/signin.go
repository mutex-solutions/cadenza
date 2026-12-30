package storetest

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// testSignin checks the storage of signing in; the owner o_1 exists.
func testSignin(t *testing.T, a access.Store) {
	t.Helper()
	testSigninAccounts(t, a)
	testSigninDevices(t, a)
	testRefreshTokens(t, a)
	testPasskeys(t, a)
	testRecoveryCodes(t, a)
	testSteps(t, a)
	testSSOAndLog(t, a)
	testRecoveryRace(t, a)
	testUnconnectedCompanySignIn(t, a)
	testGoogleCompanySignIn(t, a)
	t.Run("SigninProofs", func(t *testing.T) { testSigninProofs(t, a) })
}

func testRecoveryRace(t *testing.T, a access.Store) {
	t.Helper()
	s := access.NewSignin(access.SigninDeps{Store: a, Clock: kernel.NewFakeClock(t0), Pub: eventlog.NewBus(0)})
	codes, err := s.NewRecoveryCodes(ctx, "o_2")
	must(t, err)
	must(t, a.SaveSigninSettings(ctx, []byte(`{"sso":{"on":true,"only":true}}`), t0))
	_, err = s.RecoverySignin(ctx, access.Client{}, codes.Codes[0])
	if !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("refused recovery: %v", err)
	}
	must(t, a.SaveSigninSettings(ctx, []byte(`{}`), t0))
	var errs [2]error
	concurrently(len(errs), func(i int) {
		_, errs[i] = s.RecoverySignin(ctx, access.Client{}, codes.Codes[0])
	})
	if errs[0] != nil {
		errs[0], errs[1] = errs[1], errs[0]
	}
	if errs[0] != nil || !kernel.Is(errs[1], kernel.KindUnauthorized) {
		t.Fatalf("want one sign-in and one refusal, got %v", errs)
	}
}

// company is a provider that signs in whoever has the verified address.
type company struct{ email, nonce, hd string }

func (c *company) AuthURL(_ context.Context, _ access.SSOConfig, r access.SSORequest) (string, error) {
	c.nonce = r.Nonce
	return "https://id.example.com/auth?state=" + r.State, nil
}

func (c *company) Exchange(context.Context, access.SSOConfig, string, string, string) (*access.SSOClaims, error) {
	return &access.SSOClaims{Issuer: "https://id.example.com", Subject: "new " + c.email, Nonce: c.nonce, Email: c.email, EmailVerified: true}, nil
}

// testUnconnectedCompanySignIn: a company sign-in whose address an account has
// already names what helps that account, by its role and SSO only.
func testUnconnectedCompanySignIn(t *testing.T, a access.Store) {
	t.Helper()
	provider := &company{}
	s := access.NewSignin(access.SigninDeps{Store: a, Clock: kernel.NewFakeClock(t0), Pub: eventlog.NewBus(0), SSO: provider, BaseURL: "https://cadenza.test"})
	c := access.Client{IP: "203.0.113.7", Binding: "cookie-c"}
	for _, tc := range []struct{ email, only, want string }{
		{"you@example.com", "false", kernel.ReasonSSOAccountExists},
		{"you@example.com", "true", kernel.ReasonSSOOnly},
		{"me@example.com", "true", kernel.ReasonSSOAccountExists}, // the owner
	} {
		must(t, a.SaveSigninSettings(ctx, []byte(`{"sso":{"on":true,"issuer":"https://id.example.com","only":`+tc.only+`}}`), t0))
		provider.email = tc.email
		out, err := s.SSOStart(ctx, c, nil, access.SSOStartInput{})
		must(t, err)
		_, state, _ := strings.Cut(out.URL, "state=")
		if _, _, err = s.SSOFinish(ctx, c, state, "code"); !kernel.HasReason(err, tc.want) {
			t.Fatalf("%s, SSO only %s: want the code %s, got %v", tc.email, tc.only, tc.want, err)
		}
	}
	must(t, a.SaveSigninSettings(ctx, []byte(`{}`), t0))
}

func testSigninAccounts(t *testing.T, a access.Store) {
	t.Helper()
	// The owner's account (package account adopts it from owners at start).
	must(t, a.CreateSigninAccount(ctx, &access.Account{ID: owner, Role: access.AccountOwner, CreatedAt: t0}))
	testPendingEmail(t, a)
	testEmailConflict(t, a)
	must(t, a.SetSigninRole(ctx, "o_2", access.AccountAdmin, true))
	got, err := a.Account(ctx, "o_2")
	must(t, err)
	if got.Role != access.AccountAdmin || !got.RoleFromSSO || got.Email != "you@example.com" || got.PendingEmail != "me@example.com" {
		t.Fatalf("account = %+v", got)
	}
	must(t, a.SetSigninRole(ctx, "o_2", access.AccountAdmin, false))
	got, err = a.Account(ctx, "o_2")
	must(t, err)
	if got.RoleFromSSO {
		t.Fatalf("a local role kept the provider's mark: %+v", got)
	}
	wantNotFound(t, a.SetSigninRole(ctx, "o_none", access.AccountAdmin, true))
	if o, err := a.GetOwner(ctx); err != nil || o.ID != owner {
		t.Fatalf("the first account stays the owner: %+v %v", o, err)
	}
}

func testPendingEmail(t *testing.T, a access.Store) {
	t.Helper()
	must(t, a.SetPendingAccountEmail(ctx, owner, "me@example.com"))
	pending, err := a.Account(ctx, owner)
	must(t, err)
	if pending.Email != "" || pending.PendingEmail != "me@example.com" {
		t.Fatalf("pending account = %+v", pending)
	}
	_, err = a.AccountByEmail(ctx, "me@example.com")
	wantNotFound(t, err) // a pending address never identifies an account
	ok, err := a.VerifyAccountEmail(ctx, owner, "me@example.com")
	must(t, err)
	if !ok {
		t.Fatal("verify pending email")
	}
	acct, err := a.AccountByEmail(ctx, "me@example.com")
	must(t, err)
	if acct.ID != owner || acct.Role != access.AccountOwner || acct.PendingEmail != "" {
		t.Fatalf("account by email = %+v", acct)
	}
	if ok, err := a.VerifyAccountEmail(ctx, owner, "me@example.com"); err != nil || ok {
		t.Fatalf("verifying a cleared address: %v %v", ok, err)
	}
	_, err = a.AccountByEmail(ctx, "")
	wantNotFound(t, err)
}

func testEmailConflict(t *testing.T, a access.Store) {
	t.Helper()
	other := &access.Account{ID: "o_2", Email: "me@example.com", Role: access.AccountMember, CreatedAt: t0}
	if err := a.CreateSigninAccount(ctx, other); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("two accounts with one email: %v", err)
	}
	other.Email = "you@example.com"
	must(t, a.CreateSigninAccount(ctx, other))
	must(t, a.SetPendingAccountEmail(ctx, "o_2", "me@example.com"))
	if _, err := a.VerifyAccountEmail(ctx, "o_2", "me@example.com"); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("taking another account's verified email: %v", err)
	}
}

func testSigninDevices(t *testing.T, a access.Store) {
	t.Helper()
	d := &accessdomain.Device{ID: "d_1", Account: owner, Kind: accessdomain.DeviceBrowser, Name: "Firefox on Linux", Where: "203.0.113.7",
		Method: "passkey", TokenHash: "dt1", TokenExpiresAt: t0.Add(time.Hour), CreatedAt: t0, LastUsedAt: t0,
		ExpiresAt: t0.Add(time.Hour), Idle: 12 * time.Hour}
	must(t, a.CreateSigninDevice(ctx, d))
	must(t, a.CreateSigninDevice(ctx, &accessdomain.Device{ID: "d_2", Account: owner, Kind: accessdomain.DeviceApp, Name: "Pixel", Method: "email",
		TokenHash: "dt2", TokenExpiresAt: t0, CreatedAt: t0, LastUsedAt: t0, ExpiresAt: t0.Add(time.Hour), ApprovedBy: "d_1"}))
	readSigninDevices(t, a, d)
	must(t, a.TouchSigninDevice(ctx, "d_1", t0.Add(time.Minute)))
	ok, err := a.RenewSigninDevice(ctx, access.DeviceRenewal{ID: "d_2", TokenHash: "dt2b", TokenExpiresAt: t0.Add(time.Minute),
		ExpiresAt: t0.Add(2 * time.Hour), At: t0.Add(time.Minute)})
	if err != nil || !ok {
		t.Fatalf("renew: %v %v", ok, err)
	}
	_, err = a.GetSigninDeviceByToken(ctx, "dt2")
	wantNotFound(t, err)
	ds, err := a.ListSigninDevices(ctx, owner, t0)
	must(t, err)
	if len(ds) != 2 || ds[0].ID != "d_1" {
		t.Fatalf("devices, last used first = %+v", ds)
	}
	n, err := a.EndOtherSigninDevices(ctx, owner, "d_1", t0)
	if err != nil || n != 1 {
		t.Fatalf("end others = %d %v", n, err)
	}
	if ok, _ := a.RenewSigninDevice(ctx, access.DeviceRenewal{ID: "d_2", TokenHash: "dt2c", At: t0}); ok {
		t.Fatal("a signed-out device must not renew")
	}
	if ok, _ := a.EndSigninDevice(ctx, "o_other", "d_1", t0); ok {
		t.Fatal("another account ended my device")
	}
	if ok, _ := a.EndSigninDevice(ctx, owner, "d_1", t0); !ok {
		t.Fatal("end device")
	}
	if ds, _ := a.ListSigninDevices(ctx, owner, t0); len(ds) != 0 {
		t.Fatalf("ended devices are not listed: %+v", ds)
	}
}

// readSigninDevices reads back d_1 as stored and d_2 as approved by it.
func readSigninDevices(t *testing.T, a access.Store, d *accessdomain.Device) {
	t.Helper()
	if app, err := a.GetSigninDevice(ctx, "d_2"); err != nil || app.ApprovedBy != d.ID {
		t.Fatalf("approved device = %+v %v", app, err)
	}
	got, err := a.GetSigninDeviceByToken(ctx, d.TokenHash)
	must(t, err)
	if got.Idle != d.Idle || got.Where != d.Where || !got.ExpiresAt.Equal(d.ExpiresAt) || got.ApprovedBy != "" {
		t.Fatalf("device = %+v", got)
	}
}

func testRefreshTokens(t *testing.T, a access.Store) {
	t.Helper()
	must(t, a.CreateRefreshToken(ctx, &access.RefreshToken{TokenHash: "rt1", DeviceID: "d_2", Account: owner, CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)}))
	if ok, err := a.UseRefreshToken(ctx, "rt1", t0); err != nil || !ok {
		t.Fatalf("first use: %v %v", ok, err)
	}
	if ok, _ := a.UseRefreshToken(ctx, "rt1", t0); ok {
		t.Fatal("a refresh token works once")
	}
	rt, err := a.GetRefreshToken(ctx, "rt1")
	must(t, err)
	if rt.UsedAt == nil || rt.DeviceID != "d_2" {
		t.Fatalf("refresh token = %+v", rt)
	}
}

func testPasskeys(t *testing.T, a access.Store) {
	t.Helper()
	pk := &access.Passkey{ID: []byte{1, 2, 3}, Account: owner, Name: "Laptop", RequireVerification: true, PublicKey: []byte{9, 9}, SignCount: 4,
		AAGUID: make([]byte, 16), Transports: []string{"internal", "hybrid"}, BackupEligible: true, CreatedAt: t0, LastUsedAt: t0}
	must(t, a.CreatePasskey(ctx, pk))
	pk.SignCount, pk.BackupState, pk.LastUsedAt = 5, true, t0.Add(time.Hour)
	must(t, a.UsePasskey(ctx, pk))
	got, err := a.GetPasskey(ctx, []byte{1, 2, 3})
	must(t, err)
	if !got.RequireVerification || got.SignCount != 5 || !got.BackupState || len(got.Transports) != 2 || string(got.PublicKey) != string([]byte{9, 9}) {
		t.Fatalf("passkey = %+v", got)
	}
	if ok, _ := a.DeletePasskey(ctx, "o_other", pk.ID); ok {
		t.Fatal("another account deleted my passkey")
	}
	if pks, _ := a.ListPasskeys(ctx, owner); len(pks) != 1 {
		t.Fatalf("passkeys = %+v", pks)
	}
	own, err := a.PasskeySettings(ctx, owner)
	must(t, err)
	if keys := own.Passkeys; own.OldCodes || own.Server != nil || len(keys) != 1 || keys[0].Name != pk.Name || !keys[0].RequireVerification || !keys[0].BackupState {
		t.Fatalf("passkey settings = %+v", own)
	}
	if ok, _ := a.DeletePasskey(ctx, owner, pk.ID); !ok {
		t.Fatal("delete passkey")
	}
	_, err = a.GetPasskey(ctx, pk.ID)
	wantNotFound(t, err)
}

func testRecoveryCodes(t *testing.T, a access.Store) {
	t.Helper()
	must(t, a.ReplaceRecoveryCodes(ctx, owner, []string{"c1", "c2"}, t0))
	must(t, a.ReplaceRecoveryCodes(ctx, owner, []string{"c3"}, t0))
	own, err := a.PasskeySettings(ctx, owner)
	must(t, err)
	if !own.OldCodes || len(own.Passkeys) != 0 {
		t.Fatal("missing reminder")
	}
	_, err = a.UseRecoveryCode(ctx, "c1", t0)
	wantNotFound(t, err)
	who, err := a.UseRecoveryCode(ctx, "c3", t0)
	if err != nil || who != owner {
		t.Fatalf("use code: %q %v", who, err)
	}
	own, err = a.PasskeySettings(ctx, owner)
	must(t, err)
	if own.OldCodes {
		t.Fatal("no unused codes left")
	}
	_, err = a.UseRecoveryCode(ctx, "c3", t0)
	wantNotFound(t, err)
}

func testSteps(t *testing.T, a access.Store) {
	t.Helper()
	st := &access.Step{IDHash: "sh1", Kind: access.StepEmailVerify, Account: owner, BindingHash: "b", Data: []byte(`{"x":1}`),
		CreatedAt: t0, ExpiresAt: t0.Add(time.Minute)}
	must(t, a.CreateStep(ctx, st))
	must(t, a.CreateStep(ctx, &access.Step{IDHash: "sh2", Kind: access.StepSSO, Data: []byte("{}"), CreatedAt: t0, ExpiresAt: t0}))
	must(t, a.CreateStep(ctx, &access.Step{IDHash: "sh3", Kind: access.StepAppCode, Data: []byte("{}"), CreatedAt: t0, ExpiresAt: t0.Add(time.Minute)}))
	must(t, a.DeleteSteps(ctx, access.StepAppCode))
	_, err := a.TakeStep(ctx, access.StepAppCode, "sh3")
	wantNotFound(t, err)
	_, err = a.TakeStep(ctx, access.StepSSO, "sh1")
	wantNotFound(t, err)
	got, err := a.TakeStep(ctx, access.StepEmailVerify, "sh1")
	must(t, err)
	if got.Account != owner || got.BindingHash != "b" || string(got.Data) != `{"x":1}` {
		t.Fatalf("step = %+v", got)
	}
	_, err = a.TakeStep(ctx, access.StepEmailVerify, "sh1")
	wantNotFound(t, err)
	if n, err := a.DeleteExpiredSteps(ctx, t0); err != nil || n != 1 {
		t.Fatalf("delete expired = %d %v", n, err)
	}
}

func testSSOAndLog(t *testing.T, a access.Store) {
	t.Helper()
	must(t, a.LinkSSO(ctx, "https://id.example.com", "sub-1", owner, t0))
	who, err := a.SSOAccount(ctx, "https://id.example.com", "sub-1")
	if err != nil || who != owner {
		t.Fatalf("sso account = %q %v", who, err)
	}
	_, err = a.SSOAccount(ctx, "https://other.example.com", "sub-1")
	wantNotFound(t, err)
	must(t, a.LinkSSO(ctx, "https://id.example.com", "sub-2", owner, t0))
	must(t, a.LinkSSO(ctx, "https://more.example.com", "sub-3", "o_other", t0))
	if got, err := a.SSOIssuers(ctx, owner); err != nil || !slices.Equal(got, []string{"https://id.example.com"}) {
		t.Fatalf("issuers = %q %v", got, err)
	}
	for i := range 3 {
		must(t, a.AppendSecurity(ctx, &access.SecurityEntry{ID: kernel.NewID("sl"), Account: owner, At: t0.Add(time.Duration(i) * time.Minute),
			Kind: "signin", Where: "203.0.113.7"}))
	}
	log, err := a.SecurityLog(ctx, owner, 2)
	must(t, err)
	if len(log) != 2 || !log[0].At.Equal(t0.Add(2*time.Minute)) || log[0].Where != "203.0.113.7" {
		t.Fatalf("security log, newest first = %+v", log)
	}
	_, err = a.SigninSettings(ctx)
	wantNotFound(t, err)
	must(t, a.SaveSigninSettings(ctx, []byte(`{"passkey":true}`), t0))
	must(t, a.SaveSigninSettings(ctx, []byte(`{"passkey":false}`), t0))
	raw, err := a.SigninSettings(ctx)
	if err != nil || string(raw) != `{"passkey":false}` {
		t.Fatalf("settings = %s %v", raw, err)
	}
	if own, err := a.PasskeySettings(ctx, owner); err != nil || string(own.Server) != `{"passkey":false}` {
		t.Fatalf("settings read with the passkeys = %s %v", own.Server, err)
	}
}
