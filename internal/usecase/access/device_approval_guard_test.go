package access_test

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// What a device approved by code may do, and how its code is handed out.

func TestDeviceCodeIsLongerOnAPublicServer(t *testing.T) {
	local, _, _ := localEnv(t)
	short, err := local.Access.RequestDevice(ctx, ask("Tablet"))
	must(t, err)
	public := newSigninEnv(t)
	long, err := public.Access.RequestDevice(ctx, install("Fold", installA))
	must(t, err)
	if len(short.Code) != 7 || len(long.Code) != 9 {
		t.Fatalf("codes %q (Local) and %q (Public); want 6 and 8 characters", short.Code, long.Code)
	}
	if _, err := public.Access.LookupDevice(ctx, public.owner, strings.ToLower(strings.ReplaceAll(long.Code, "-", ""))); err != nil {
		t.Fatalf("the long code typed without its dash: %v", err)
	}
}

func TestWaitingDevicesAreCapped(t *testing.T) {
	e := newSigninEnv(t)
	now := e.Clock.Now()
	must(t, e.Store.Access().InTx(ctx, func(r access.Repo) error {
		for i := range 5000 {
			err := r.CreateDeviceRequest(ctx, &access.DeviceRequest{ID: fmt.Sprintf("dr_%d", i), Code: fmt.Sprintf("C%07d", i),
				SecretHash: "h", Name: "Flood", Status: access.DeviceRequestPending, CreatedAt: now, ExpiresAt: now.Add(access.DeviceRequestTTL)})
			if err != nil {
				return err
			}
		}
		return nil
	}))
	_, err := e.Access.RequestDevice(ctx, install("Fold", installA))
	wantKind(t, err, kernel.KindRateLimited)
	e.Clock.Advance(access.DeviceRequestTTL)
	if _, err := e.Access.RequestDevice(ctx, install("Fold", installA)); err != nil {
		t.Fatalf("once the flood ran out: %v", err)
	}
}

// Wrong codes sent at once are counted before any is looked up, and codes
// that match are given back.
func TestDeviceCodeGuessesHoldForABurst(t *testing.T) {
	e := newSigninEnv(t)
	req, err := e.Access.RequestDevice(ctx, install("Fold", installA))
	must(t, err)
	for range 30 {
		if _, err := e.Access.LookupDevice(ctx, e.owner, req.Code); err != nil {
			t.Fatalf("a right code used up the allowance: %v", err)
		}
	}
	var wrong atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := e.Access.LookupDevice(ctx, e.owner, fmt.Sprintf("ZZZZ%04d", i))
			if kernel.Is(err, kernel.KindNotFound) {
				wrong.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if n := wrong.Load(); n != 10 {
		t.Fatalf("%d wrong codes were looked up in a burst, want 10", n)
	}
}

func TestExpiredDeviceCodeCountsAsWrong(t *testing.T) {
	e := newSigninEnv(t)
	req, err := e.Access.RequestDevice(ctx, install("Fold", installA))
	must(t, err)
	e.Clock.Advance(access.DeviceRequestTTL)
	for range 10 {
		_, err := e.Access.LookupDevice(ctx, e.owner, req.Code)
		wantKind(t, err, kernel.KindConflict)
	}
	_, err = e.Access.LookupDevice(ctx, e.owner, req.Code)
	wantKind(t, err, kernel.KindRateLimited)
}

// verifyOwnerEmail gives the owner a verified address, for the emails a
// sign-in by code sends.
func verifyOwnerEmail(t *testing.T, e *signinEnv) {
	t.Helper()
	must(t, e.sg.SetEmail(ctx, e.owner.Owner, "long@example.com"))
	must(t, e.sg.VerifyEmail(ctx, e.owner.Owner, verifyToken(t, e.SigninMail)))
}

func TestSignInByCodeIsEmailedAndNamesTheAccount(t *testing.T) {
	e := newSigninEnv(t)
	verifyOwnerEmail(t, e)
	_, _, out := letPhoneIn(t, e)
	if out.Account != "long@example.com" {
		t.Fatalf("the phone is told it joined %q", out.Account)
	}
	sent := e.SigninMail.Sent()
	last := sent[len(sent)-1]
	if last.To != "long@example.com" || !strings.Contains(last.Text, "Fold was signed in") || !strings.Contains(last.Text, "192.168.1.20") ||
		!strings.Contains(last.Text, "sign it out") {
		t.Fatalf("notice: %+v", last)
	}
}

func TestDeviceApprovedByCodeCantChangeSecurity(t *testing.T) {
	e := newSigninEnv(t)
	_, _, out := letPhoneIn(t, e)
	phone := e.auth(t, out.Token)

	wantKind(t, e.sg.SecurityChange(ctx, phone), kernel.KindForbidden)
	wantKind(t, e.sg.EndOtherDevices(ctx, phone), kernel.KindForbidden)
	if list, _ := e.sg.Devices(ctx, e.owner); len(list.Devices) != 2 {
		t.Fatalf("the phone signed others out: %+v", list.Devices)
	}

	// The person's own fresh sign-in may; an old one has to sign in again.
	must(t, e.sg.SecurityChange(ctx, e.owner))
	e.Clock.Advance(11 * time.Minute)
	wantKind(t, e.sg.SecurityChange(ctx, e.owner), kernel.KindForbidden)
	must(t, e.sg.EndOtherDevices(ctx, e.owner))
}

func TestSecurityChangeInLocalModeKeepsTrustedDevices(t *testing.T) {
	e := newSigninEnv(t)
	local := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Local: func() bool { return true }})
	trusted := &accessdomain.Principal{Role: accessdomain.RoleOwner, Owner: e.owner.Owner}
	must(t, local.SecurityChange(ctx, trusted))
	wantKind(t, e.sg.SecurityChange(ctx, trusted), kernel.KindForbidden)
}

// A device approved by code ends when the sign-in that approved it would,
// and renews no further.
func TestDeviceApprovedByCodeEndsWithItsApprover(t *testing.T) {
	e := newSigninEnv(t)
	e.Clock.Advance(time.Hour)
	by, err := e.Store.Access().GetSigninDevice(ctx, e.owner.DeviceID)
	must(t, err)

	req, _ := e.Access.RequestDevice(ctx, access.DeviceAsk{Name: "Firefox", Kind: access.DeviceKindBrowser, InstallID: installB})
	dev, err := e.Access.ApproveDevice(ctx, e.owner, req.Code)
	must(t, err)
	poll := collect(t, e, req)
	got, err := e.Store.Access().GetSigninDevice(ctx, dev.ID)
	must(t, err)
	if !got.ExpiresAt.Equal(by.ExpiresAt) || poll.CookieUntil.After(by.ExpiresAt) {
		t.Fatalf("approved browser ends %v (cookie %v), approver %v", got.ExpiresAt, poll.CookieUntil, by.ExpiresAt)
	}
	if _, renews := got.Renewal(by.ExpiresAt.Add(-time.Minute)); renews {
		t.Fatal("a browser approved by code renewed its session")
	}
	browserTok := poll.Out.Token
	_, err = e.sg.AppCode(ctx, e.auth(t, browserTok), access.AppCodeInput{Challenge: strings.Repeat("c", 43), Redirect: "cadenza://signin"})
	wantKind(t, err, kernel.KindForbidden)

	out := approvePhone(t, e)
	e.Clock.Advance(time.Hour)
	next, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: out.RefreshToken})
	must(t, err)
	phone := e.auth(t, next.AccessToken)
	pd, err := e.Store.Access().GetSigninDevice(ctx, phone.DeviceID)
	must(t, err)
	if pd.ExpiresAt.After(by.ExpiresAt) {
		t.Fatalf("approved phone renewed to %v, past its approver's %v", pd.ExpiresAt, by.ExpiresAt)
	}
}

// A member who lost their passkey gets in with a code from a device that is still signed in, also where only company
// sign-in is allowed, but can't add a passkey from there.
func TestLostPasskeyCodeFromASignedInDevice(t *testing.T) {
	e := newSigninEnv(t)
	mai := ssoMember(t, e)
	s, err := e.sg.Settings(ctx)
	must(t, err)
	s.SSO.Only = true
	_, err = e.sg.SetSettings(ctx, e.owner, s)
	must(t, err)
	req, err := e.Access.RequestDevice(ctx, access.DeviceAsk{Name: "Firefox", Kind: access.DeviceKindBrowser, InstallID: installB})
	must(t, err)
	_, err = e.Access.ApproveDevice(ctx, mai, req.Code)
	must(t, err)
	in := e.auth(t, collect(t, e, req).Out.Token)
	if in.Owner != mai.Owner {
		t.Fatalf("signed in as %s, want %s", in.Owner, mai.Owner)
	}
	wantKind(t, e.sg.SecurityChange(ctx, in), kernel.KindForbidden)
}

// approvePhone is the owner's browser letting a phone in by code.
func approvePhone(t *testing.T, e *signinEnv) access.DevicePollOutput {
	t.Helper()
	req, err := e.Access.RequestDevice(ctx, install("Fold", installA))
	must(t, err)
	_, err = e.Access.ApproveDevice(ctx, e.owner, req.Code)
	must(t, err)
	return collect(t, e, req).Out
}

func TestClientsListSaysWhoApprovedByCode(t *testing.T) {
	e := newSigninEnv(t)
	_, id, _ := letPhoneIn(t, e)
	list, err := e.sg.Devices(ctx, e.owner)
	must(t, err)
	approvedBy := func(list access.SigninDeviceList, want string) {
		t.Helper()
		for _, d := range list.Devices {
			w := ""
			if d.ID == id {
				w = want
			}
			if d.ApprovedBy != w {
				t.Fatalf("%s approved by %q, want %q", d.Name, d.ApprovedBy, w)
			}
		}
	}
	// The approver reads its own list: a name would not say it is this one.
	approvedBy(list, "this device")

	by, err := e.Store.Access().GetSigninDevice(ctx, e.owner.DeviceID)
	must(t, err)
	other := *e.owner
	other.DeviceID = id
	list, err = e.sg.Devices(ctx, &other)
	must(t, err)
	approvedBy(list, by.Name)
}

// A browser that sent no User-Agent is only "Browser": naming it as the
// approver would name nothing.
func TestClientsListDoesNotNameAnUnnamedApprover(t *testing.T) {
	e := newSigninEnv(t)
	e.addPasskey(t)
	g, err := e.passkeyLogin(t, access.Client{IP: "198.51.100.9"})
	must(t, err)
	req, err := e.Access.RequestDevice(ctx, install("Fold", installA))
	must(t, err)
	dev, err := e.Access.ApproveDevice(ctx, e.auth(t, g.Token), req.Code)
	must(t, err)
	collect(t, e, req)
	list, err := e.sg.Devices(ctx, e.owner)
	must(t, err)
	i := slices.IndexFunc(list.Devices, func(d access.SigninDevice) bool { return d.ID == dev.ID })
	if i < 0 || list.Devices[i].ApprovedBy != "another device" {
		t.Fatalf("the approved device: %+v", list.Devices)
	}
}
