package storetest

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

func ssoInviteTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"SSOInvites":        testSSOInvites,
		"SSOInvitesUsed":    testSSOInvitesUsed,
		"SSOInvitesNewest":  testSSOInvitesNewest,
		"SSOInvitesConnect": testSSOInvitesConnect,
		"SSOInvitesAtOnce":  testSSOInvitesAtOnce,
	}
}

const ssoOwner = kernel.OwnerID("o_owner")

// companyProvider answers a code with the claims kept for it. With meet set,
// every answer waits until all that are expected have asked.
type companyProvider struct {
	mu     sync.Mutex
	nonces map[string]string // by the challenge of the verifier
	people map[string]access.SSOClaims
	meet   *sync.WaitGroup
}

func (p *companyProvider) AuthURL(_ context.Context, c access.SSOConfig, r access.SSORequest) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.nonces[r.CodeChallenge] = r.Nonce
	return c.Issuer + "/auth?state=" + r.State, nil
}

func (p *companyProvider) Exchange(_ context.Context, c access.SSOConfig, code, verifier, _ string) (*access.SSOClaims, error) {
	p.mu.Lock()
	claims := p.people[code]
	claims.Issuer, claims.Nonce = c.Issuer, p.nonces[access.PKCEChallenge(verifier)]
	p.mu.Unlock()
	if p.meet != nil {
		p.meet.Done()
		p.meet.Wait()
	}
	return &claims, nil
}

type noMail struct{}

func (noMail) Enabled() bool                            { return true }
func (noMail) Send(context.Context, account.Mail) error { return nil }

// ssoTeam is a Public server with company sign-in for acme.dev.
type ssoTeam struct {
	s        Store
	clock    *kernel.FakeClock
	accounts *account.Service
	access   *access.Service
	signin   *access.Signin
	provider *companyProvider
}

func newSSOTeam(t *testing.T, s Store) *ssoTeam {
	t.Helper()
	e := &ssoTeam{s: s, clock: kernel.NewFakeClock(t0), provider: &companyProvider{nonces: map[string]string{}, people: map[string]access.SSOClaims{}}}
	bus := eventlog.NewBus(0)
	e.accounts = account.NewService(account.Deps{Bus: bus, Store: s.Account(), Settings: s.Settings(), Mailer: noMail{}, Clock: e.clock,
		Config: account.Config{ModeEnv: account.ModePublic, PublicURL: "https://cadenza.test", InvitesPerDay: 100}})
	e.accounts.UseInviteSignIn(func(context.Context) (bool, error) { return true, nil })
	e.access = access.NewService(s.Access(), e.clock, bus)
	e.signin = access.NewSignin(access.SigninDeps{Store: s.Access(), Clock: e.clock, Pub: bus, SSO: e.provider, BaseURL: "https://cadenza.test",
		Gate: e.accounts, Invites: e.accounts})
	e.access.UseGate(e.accounts)
	e.addAccount(t, ssoOwner, account.RoleOwner)
	must(t, e.accounts.Load(ctx))
	return e
}

func (e *ssoTeam) addAccount(t *testing.T, id kernel.OwnerID, role string) {
	t.Helper()
	must(t, e.s.Account().CreateAccount(ctx, &account.Account{ID: id, Email: string(id[2:]) + "@x.dev", Role: role, CreatedAt: t0}))
}

// settings stores the company sign-in for acme.dev with the groups named.
func (e *ssoTeam) settings(t *testing.T, group, adminGroup string) {
	t.Helper()
	g, err := e.signin.Open(ctx, access.Client{Binding: "owner"}, ssoOwner, access.MethodPassword)
	must(t, err)
	p, err := e.access.Authenticate(ctx, g.Token)
	must(t, err)
	_, err = e.signin.SetSettings(ctx, p, access.SigninSettings{Passkey: true, EmailLink: true, SSO: &access.SSOSettingsView{On: true, Name: "Acme SSO",
		Issuer: "https://id.acme.dev", ClientID: "cadenza", ClientSecret: "made-up", Domains: []string{"acme.dev"}, Group: group, AdminGroup: adminGroup}})
	must(t, err)
}

// invite invites who@acme.dev as the owner and returns the invitation's id and token.
func (e *ssoTeam) invite(t *testing.T, who, role string) (id, token string) {
	t.Helper()
	out, err := e.accounts.Invite(ctx, ssoOwner, account.InviteInput{Email: who + "@acme.dev", Role: role})
	must(t, err)
	_, token, _ = strings.Cut(out.Link, account.InvitePath)
	return out.ID, token
}

// enter comes in through the company sign-in as the person kept for code.
func (e *ssoTeam) enter(code string) (kernel.OwnerID, error) {
	c := access.Client{Binding: "browser of " + code}
	out, err := e.signin.SSOStart(ctx, c, nil, access.SSOStartInput{})
	if err != nil {
		return "", err
	}
	return e.finish(c, out, code)
}

func (e *ssoTeam) finish(c access.Client, out access.SSOStartOutput, code string) (kernel.OwnerID, error) {
	u, err := url.Parse(out.URL)
	if err != nil {
		return "", err
	}
	g, _, err := e.signin.SSOFinish(ctx, c, u.Query().Get("state"), code)
	if err != nil {
		return "", err
	}
	return g.Device.Account, nil
}

// usedBy is who used the invitation with this token; "" while nobody has.
func (e *ssoTeam) usedBy(t *testing.T, token string) kernel.OwnerID {
	t.Helper()
	inv, err := e.s.Account().GetInviteByToken(ctx, kernel.HashSecret(token))
	must(t, err)
	if inv.AcceptedBy != "" && inv.ClosedAt == nil {
		t.Errorf("%s is used and still open", inv.ID)
	}
	return inv.AcceptedBy
}

func (e *ssoTeam) wantRole(t *testing.T, id kernel.OwnerID, want string) {
	t.Helper()
	a, err := e.s.Account().GetAccount(ctx, id)
	must(t, err)
	if a.Role != want {
		t.Errorf("%s came in as %s, want %s", a.Email, a.Role, want)
	}
}

// wantInvite checks the invitation of who@acme.dev after id came in: whether id
// used it, and whether it is open still, for its link and on the Invites page.
func (e *ssoTeam) wantInvite(t *testing.T, who, token string, id kernel.OwnerID, used, open bool) {
	t.Helper()
	if by := e.usedBy(t, token); used && by != id || !used && by != "" {
		t.Errorf("used by %q, want it used: %v", by, used)
	}
	_, err := e.accounts.CheckInvite(ctx, token)
	if open && err != nil || !open && !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("the emailed link: %v, want it to work: %v", err, open)
	}
	if e.waiting(t, who+"@acme.dev") != open {
		t.Errorf("on the Invites page: %v, want %v", !open, open)
	}
}

// waiting reports whether the Invites page shows an invitation to email.
func (e *ssoTeam) waiting(t *testing.T, email string) bool {
	t.Helper()
	list, err := e.accounts.Invites(ctx)
	must(t, err)
	for _, i := range list.Invites {
		if i.Email == email {
			return true
		}
	}
	return false
}

// Somebody who comes in through the company sign-in for the first time gets
// the role of the invitation that waits for their confirmed address, unless a
// group decides, and the invitation is used. It lets nobody in by itself.
func testSSOInvites(t *testing.T, s Store) {
	e := newSSOTeam(t, s)
	const admin, member = account.RoleAdmin, account.RoleMember
	for name, c := range map[string]struct {
		invited           string // the invitation's role
		group, adminGroup string // the server's
		change            func(*access.SSOClaims)
		before            func(t *testing.T, id, token string)
		role              string // "" when they may not come in
		used              bool
	}{
		"admin":  {invited: admin, role: admin, used: true},
		"member": {invited: member, role: member, used: true},
		"the address in capitals": {invited: admin, role: admin, used: true,
			change: func(c *access.SSOClaims) { c.Email = strings.ToUpper(c.Email) }},
		"another address": {invited: admin, role: member,
			change: func(c *access.SSOClaims) { c.Email = "not-" + c.Email }},
		"an address nobody confirmed": {invited: admin,
			change: func(c *access.SSOClaims) { c.EmailVerified = false }},
		"a domain that may not join": {invited: admin,
			change: func(c *access.SSOClaims) { c.Email = strings.Replace(c.Email, "@acme.dev", "@other.dev", 1) }},
		"not in the group that may join": {invited: admin, group: "cadenza"},
		"in the group that may join": {invited: admin, group: "cadenza", role: admin, used: true,
			change: func(c *access.SSOClaims) { c.Groups = []string{"cadenza"} }},
		"the group makes an admin": {invited: member, adminGroup: "admins", role: admin, used: true,
			change: func(c *access.SSOClaims) { c.Groups = []string{"admins"} }},
		"the group makes a member": {invited: admin, adminGroup: "admins", role: member, used: true},
		"ended": {invited: admin, role: member,
			before: func(*testing.T, string, string) { e.clock.Advance(account.InviteTTL) }},
		"revoked": {invited: admin, role: member,
			before: func(t *testing.T, id, _ string) { must(t, e.accounts.RevokeInvite(ctx, ssoOwner, id)) }},
		"invites stopped": {invited: admin, role: member,
			before: func(t *testing.T, _, token string) { must(t, e.accounts.StopInvites(ctx, token)) }},
	} {
		t.Run(name, func(t *testing.T) {
			who := strings.ReplaceAll(name, " ", "-")
			e.settings(t, c.group, c.adminGroup)
			id, token := e.invite(t, who, c.invited)
			if c.before != nil {
				c.before(t, id, token)
			}
			claims := access.SSOClaims{Subject: "sub-" + who, Email: who + "@acme.dev", EmailVerified: true, Name: who}
			if c.change != nil {
				c.change(&claims)
			}
			e.provider.people[who] = claims
			got, err := e.enter(who)
			if c.role == "" {
				if !kernel.Is(err, kernel.KindForbidden) {
					t.Fatalf("came in as %q, %v", got, err)
				}
			} else {
				must(t, err)
				e.wantRole(t, got, c.role)
			}
			e.wantInvite(t, who, token, got, c.used, !c.used && c.before == nil)
		})
	}
}

// An invitation somebody used before gives nobody else its role.
func testSSOInvitesUsed(t *testing.T, s Store) {
	e := newSSOTeam(t, s)
	e.settings(t, "", "")
	id, token := e.invite(t, "used", account.RoleAdmin)
	ok, err := s.Account().AcceptInvite(ctx, id, "o_before", e.clock.Now())
	must(t, err)
	e.provider.people["used"] = access.SSOClaims{Subject: "sub-used", Email: "used@acme.dev", EmailVerified: true}
	got, err := e.enter("used")
	must(t, err)
	e.wantRole(t, got, account.RoleMember)
	if by := e.usedBy(t, token); !ok || by != "o_before" {
		t.Errorf("used by %q", by)
	}
}

// Of several invitations for one address the newest that still works counts:
// one whose sender is no admin any more, or suspended, does not. The others
// stay as they are, and no page shows them.
func testSSOInvitesNewest(t *testing.T, s Store) {
	e := newSSOTeam(t, s)
	e.settings(t, "", "")
	r := s.Account()
	const mai, alex = kernel.OwnerID("o_mai"), kernel.OwnerID("o_alex")
	e.addAccount(t, mai, account.RoleAdmin)
	e.addAccount(t, alex, account.RoleAdmin)
	for i, inv := range []account.Invite{
		{ID: "oldest", InvitedBy: ssoOwner, Role: account.RoleMember},
		{ID: "newest good", InvitedBy: ssoOwner, Role: account.RoleAdmin},
		{ID: "a member's", InvitedBy: mai, Role: account.RoleMember},
		{ID: "a suspended admin's", InvitedBy: alex, Role: account.RoleMember},
	} {
		inv.Email, inv.TokenHash, inv.CreatedAt = "carol@acme.dev", kernel.HashSecret(inv.ID), t0.Add(time.Duration(i)*time.Second)
		inv.ExpiresAt = inv.CreatedAt.Add(time.Hour)
		must(t, r.CreateInvite(ctx, &inv))
	}
	e.clock.Advance(time.Minute)
	must(t, e.accounts.SetRole(ctx, ssoOwner, mai, account.RoleMember))
	at := e.clock.Now()
	_, err := r.SetSuspended(ctx, alex, &at)
	must(t, err)

	e.provider.people["carol"] = access.SSOClaims{Subject: "sub-carol", Email: "carol@acme.dev", EmailVerified: true}
	carol, err := e.enter("carol")
	must(t, err)
	e.wantRole(t, carol, account.RoleAdmin)
	for token, want := range map[string]kernel.OwnerID{"oldest": "", "newest good": carol, "a member's": "", "a suspended admin's": ""} {
		if by := e.usedBy(t, token); by != want {
			t.Errorf("%s: used by %q, want %q", token, by, want)
		}
	}
	if e.waiting(t, "carol@acme.dev") {
		t.Error("the Invites page still shows an invitation to carol")
	}

	// Without a good one they come in as anybody else does.
	must(t, r.CreateInvite(ctx, &account.Invite{ID: "iv_dan", TokenHash: kernel.HashSecret("dan"), Email: "dan@acme.dev", Role: account.RoleAdmin,
		InvitedBy: mai, CreatedAt: at, ExpiresAt: at.Add(time.Hour)}))
	e.provider.people["dan"] = access.SSOClaims{Subject: "sub-dan", Email: "dan@acme.dev", EmailVerified: true}
	dan, err := e.enter("dan")
	must(t, err)
	e.wantRole(t, dan, account.RoleMember)
	if by := e.usedBy(t, "dan"); by != "" {
		t.Errorf("used by %q", by)
	}
}

// Connecting a company account to an account that is there changes neither its
// role nor an invitation for the company's address.
func testSSOInvitesConnect(t *testing.T, s Store) {
	e := newSSOTeam(t, s)
	e.settings(t, "", "")
	e.addAccount(t, "o_bo", account.RoleMember)
	_, token := e.invite(t, "bo", account.RoleAdmin)
	e.provider.people["bo"] = access.SSOClaims{Subject: "sub-bo", Email: "bo@acme.dev", EmailVerified: true}
	c := access.Client{Binding: "bo"}
	g, err := e.signin.Open(ctx, c, "o_bo", access.MethodEmail)
	must(t, err)
	p, err := e.access.Authenticate(ctx, g.Token)
	must(t, err)
	out, err := e.signin.SSOStart(ctx, c, p, access.SSOStartInput{})
	must(t, err)
	got, err := e.finish(c, out, "bo")
	must(t, err)
	if got != "o_bo" {
		t.Errorf("connected to %s", got)
	}
	e.wantRole(t, "o_bo", account.RoleMember)
	if by := e.usedBy(t, token); by != "" || !e.waiting(t, "bo@acme.dev") {
		t.Errorf("used by %q, want it to wait still", by)
	}
}

// Two first sign-ins in the same moment make one account and use the
// invitation once.
func testSSOInvitesAtOnce(t *testing.T, s Store) {
	e := newSSOTeam(t, s)
	e.settings(t, "", "")
	for name, subjects := range map[string][2]string{"one person twice": {"sub-1", "sub-1"}, "two company accounts": {"sub-2", "sub-3"}} {
		t.Run(name, func(t *testing.T) {
			who := strings.ReplaceAll(name, " ", "-")
			_, token := e.invite(t, who, account.RoleAdmin)
			var both, done sync.WaitGroup
			both.Add(2)
			e.provider.meet = &both
			defer func() { e.provider.meet = nil }()
			var ids [2]kernel.OwnerID
			var errs [2]error
			for _, sub := range subjects {
				e.provider.people[who+sub] = access.SSOClaims{Subject: sub, Email: who + "@acme.dev", EmailVerified: true}
			}
			for i, sub := range subjects {
				done.Go(func() { ids[i], errs[i] = e.enter(who + sub) })
			}
			done.Wait()
			in := kernel.OwnerID("")
			for i, err := range errs {
				switch {
				case err != nil && !kernel.Is(err, kernel.KindConflict):
					t.Errorf("sign-in %d: %v", i, err)
				case err == nil && in != "" && in != ids[i]:
					t.Errorf("two accounts: %s and %s", in, ids[i])
				case err == nil:
					in = ids[i]
				}
			}
			if in == "" {
				t.Fatalf("nobody came in: %v", errs)
			}
			e.wantRole(t, in, account.RoleAdmin)
			if by := e.usedBy(t, token); by != in {
				t.Errorf("used by %q, want %q", by, in)
			}
		})
	}
}
