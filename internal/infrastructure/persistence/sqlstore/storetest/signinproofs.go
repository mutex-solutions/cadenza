// One-time sign-ins must agree with the devices and security log after races and rollbacks.

package storetest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

func testSigninProofs(t *testing.T, a access.Store) {
	for _, method := range []string{"recovery", "code", "link", "appEmail", "passkey", "appCode"} {
		t.Run(method, func(t *testing.T) {
			t.Run("race", func(t *testing.T) {
				p := newProofAccount(t, a)
				for round := 1; round <= 2; round++ {
					use := p.issue(t, method)
					p.race(t, use, false)
					p.check(t, round, 0)
				}
			})
			t.Run("suspension", func(t *testing.T) {
				p := newProofAccount(t, a)
				use := p.issue(t, method)
				p.suspended.Store(true)
				wantRefusal(t, use())
				p.check(t, 0, 0)
				p.race(t, use, true)
				p.check(t, 1, 0)
			})
			for _, conflicts := range []int32{1, 2, 3} {
				t.Run(fmt.Sprintf("conflicts%d", conflicts), func(t *testing.T) {
					p := newProofAccount(t, a)
					use := p.issue(t, method)
					p.conflicts.Store(conflicts)
					err := use()
					p.conflicts.Store(0)
					if err != nil {
						if !kernel.Is(err, kernel.KindConflict) {
							t.Fatal(err)
						}
						p.check(t, 0, 0)
						must(t, use())
					}
					wantRefusal(t, use())
					p.check(t, 1, 0)
				})
			}
			if method == "code" || method == "appEmail" {
				t.Run("guesses", func(t *testing.T) { newProofAccount(t, a).guesses(t, method) })
			}
		})
	}
}

func wantRefusal(t *testing.T, err error) {
	t.Helper()
	if !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("want a refused sign-in, got %v", err)
	}
}

func (p *proofAccount) race(t *testing.T, use func() error, flip bool) {
	t.Helper()
	errs := make([]error, 16)
	concurrently(len(errs), func(i int) {
		if flip {
			p.suspended.Store(i%2 == 0)
		}
		errs[i] = use()
	})
	if flip {
		// All requests may have seen the suspension. Retry once after it ends.
		p.suspended.Store(false)
		errs = append(errs, use())
	}
	wins := 0
	for _, err := range errs {
		if err == nil {
			wins++
		} else {
			wantRefusal(t, err)
		}
	}
	if wins != 1 {
		t.Fatalf("%d successful sign-ins, want one", wins)
	}
}

func (p *proofAccount) guesses(t *testing.T, method string) {
	code, submit := p.email(t, method)
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	p.suspended.Store(true)
	var errs [raceCalls]error
	parallel(func(i int) {
		if i%4 == 0 {
			errs[i] = submit(code)
		} else {
			errs[i] = submit(wrong)
		}
	})
	for _, err := range errs {
		wantRefusal(t, err)
	}
	p.suspended.Store(false)
	wantRefusal(t, submit(code))
	p.check(t, 0, access.EmailCodeTries)
}

type proofAccount struct {
	access.Store
	id        kernel.OwnerID
	sg        *access.Signin
	client    access.Client
	device    string
	mail      codeMail
	suspended atomic.Bool
	conflicts atomic.Int32
}

func (p *proofAccount) Suspended(kernel.OwnerID) bool { return p.suspended.Load() }
func (p *proofAccount) Public() bool                  { return true }
func (p *proofAccount) Me(context.Context, kernel.OwnerID) (account.Me, error) {
	return account.Me{Role: account.RoleMember}, nil
}

func (p *proofAccount) InTx(ctx context.Context, fn func(access.Repo) error) error {
	return p.Store.InTx(ctx, func(r access.Repo) error {
		if err := fn(r); err != nil {
			return err
		}
		if p.conflicts.Add(-1) >= 0 {
			return kernel.Conflict("rollback before commit")
		}
		return nil
	})
}

func newProofAccount(t *testing.T, a access.Store) *proofAccount {
	t.Helper()
	p := &proofAccount{Store: a, id: kernel.OwnerID(kernel.NewID("o")), client: access.Client{Binding: "browser", IP: "203.0.113.7"}}
	p.sg = access.NewSignin(access.SigninDeps{Store: p, Clock: kernel.NewFakeClock(t0), Pub: eventlog.NewBus(0),
		Mailer: &p.mail, Passkeys: proofPasskey{id: p.id}, BaseURL: "https://cadenza.test", Gate: p})
	must(t, a.CreateSigninAccount(ctx, &access.Account{ID: p.id, Email: string(p.id) + "@example.com", Role: access.AccountMember, CreatedAt: t0}))
	must(t, a.CreatePasskey(ctx, &access.Passkey{ID: []byte(p.id), Account: p.id, Name: "key", PublicKey: []byte("pk"), CreatedAt: t0, LastUsedAt: t0}))
	start, err := p.sg.PasskeyLoginStart(ctx)
	must(t, err)
	g, err := p.sg.PasskeyLoginFinish(ctx, p.client, access.CeremonyInput{CeremonyID: start.CeremonyID})
	must(t, err)
	p.device = g.Device.ID
	return p
}

func (p *proofAccount) check(t *testing.T, wins, wrong int) {
	t.Helper()
	devices, err := p.ListSigninDevices(ctx, p.id, t0)
	must(t, err)
	entries, err := p.SecurityLog(ctx, p.id, 100)
	must(t, err)
	var signedIn, failed int
	for _, entry := range entries {
		switch entry.Kind {
		case access.LogSignin:
			signedIn++
		case access.LogSigninFailed:
			failed++
		}
	}
	// The browser that can hand off to the app was already signed in.
	if len(devices) != wins+1 || signedIn != wins+1 || failed != wrong {
		t.Fatalf("got %d new devices, %d sign-ins and %d failures; want %d, %d and %d", len(devices)-1, signedIn-1, failed, wins, wins, wrong)
	}
}

func (p *proofAccount) issue(t *testing.T, method string) func() error {
	t.Helper()
	switch method {
	case "recovery":
		codes, err := p.sg.NewRecoveryCodes(ctx, p.id)
		must(t, err)
		return func() error { _, err := p.sg.RecoverySignin(ctx, p.client, codes.Codes[0]); return err }
	case "passkey":
		start, err := p.sg.PasskeyLoginStart(ctx)
		must(t, err)
		return func() error {
			_, err := p.sg.PasskeyLoginFinish(ctx, p.client, access.CeremonyInput{CeremonyID: start.CeremonyID})
			return err
		}
	case "appCode":
		parent := &accessdomain.Principal{Owner: p.id, DeviceID: p.device, Method: access.MethodPasskey}
		out, err := p.sg.AppCode(ctx, parent, access.AppCodeInput{Challenge: access.PKCEChallenge("v"), Redirect: "cadenza://signin"})
		must(t, err)
		u, err := url.Parse(out.URL)
		must(t, err)
		in := access.AppTokenInput{Grant: access.GrantCode, Code: u.Query().Get("code"), Verifier: "v"}
		return func() error { _, err := p.sg.AppToken(ctx, p.client, in); return err }
	default:
		value, submit := p.email(t, method)
		return func() error { return submit(value) }
	}
}

func (p *proofAccount) email(t *testing.T, method string) (string, func(string) error) {
	t.Helper()
	key := ""
	if method == "appEmail" {
		key = strings.Repeat("k", 40)
	}
	sent, err := p.sg.EmailLink(ctx, p.client, string(p.id)+"@example.com", key)
	must(t, err)
	switch method {
	case "appEmail":
		return p.mail.code(t), func(code string) error {
			_, err := p.sg.AppToken(ctx, p.client, access.AppTokenInput{Grant: access.GrantEmailCode, Attempt: sent.Attempt, AppKey: key, Code: code})
			return err
		}
	case "link":
		_, token, ok := strings.Cut(p.mail.last.Text, "#token=")
		if !ok {
			t.Fatal("no email link")
		}
		return strings.Fields(token)[0], func(link string) error { _, err := p.sg.EmailLinkFinish(ctx, p.client, link); return err }
	default:
		return p.mail.code(t), func(code string) error { _, err := p.sg.EmailCodeSignin(ctx, p.client, sent.Attempt, code); return err }
	}
}

type proofPasskey struct {
	access.Passkeys
	id kernel.OwnerID
}

func (k proofPasskey) BeginLogin() (json.RawMessage, []byte, error) {
	return json.RawMessage(`{}`), []byte("state"), nil
}

func (k proofPasskey) FinishLogin(_, _ []byte, find func([]byte, []byte) (access.PasskeyUser, error)) (*access.Passkey, error) {
	u, err := find([]byte(k.id), []byte(k.id))
	if err != nil {
		return nil, err
	}
	return &u.Credentials[0], nil
}
