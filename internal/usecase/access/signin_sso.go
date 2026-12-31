package access

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// SSOCallbackPath is the redirect URI to register with the provider.
const SSOCallbackPath = "/auth/sso/callback"

// ssoStep is what an SSO round trip keeps while the browser is at the provider.
type ssoStep struct {
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
	Return   string `json:"return"`
	// Link is the account signed in in this browser when it started: a first
	// SSO sign-in links to it instead of making an account (never by email).
	Link kernel.OwnerID `json:"link,omitempty"`
	// MayLink is whether that sign-in could change how the account signs in
	// (SecurityChange) when this started; SignIn names it.
	MayLink bool   `json:"may_link,omitempty"`
	SignIn  string `json:"sign_in,omitempty"`
}

// RedirectURI is where the provider sends the browser back.
func (s *Signin) RedirectURI() string { return s.d.BaseURL + SSOCallbackPath }

// SSOStart begins a company SSO sign-in in the browser that asked: a fresh
// state, nonce and PKCE verifier, kept on the server. current is who is
// already signed in in this browser, or nil.
func (s *Signin) SSOStart(ctx context.Context, c Client, current *accessdomain.Principal, in SSOStartInput) (SSOStartOutput, error) {
	st, err := s.settings(ctx, s.d.Store)
	if err != nil {
		return SSOStartOutput{}, err
	}
	if !st.SSO.On || s.d.SSO == nil {
		return SSOStartOutput{}, errSSOOff()
	}
	if c.Binding == "" {
		return SSOStartOutput{}, kernel.Invalid("this browser has no sign-in cookie").WithFix("allow cookies for this site and try again")
	}
	step := ssoStep{Nonce: kernel.NewSecret(""), Verifier: kernel.NewSecret(""), Return: safeReturn(in.Return)}
	if current != nil {
		// Connecting a company account is a change of how the account signs
		// in; signing in with one connected before is not.
		err := s.SecurityChange(ctx, current)
		if kernel.Is(err, kernel.KindForbidden) {
			// Said before the browser leaves for the provider. With one
			// connected, firstSSO decides: only the answer says which it is.
			err = s.connectedBefore(ctx, st.SSO, current.Owner)
		} else if err == nil {
			step.MayLink = true
		}
		if err != nil {
			return SSOStartOutput{}, err
		}
		step.Link, step.SignIn = current.Owner, current.SignIn()
	}
	state, err := s.newStep(ctx, StepSSO, "", c.Binding, step, EmailLinkTTL)
	if err != nil {
		return SSOStartOutput{}, err
	}
	u, err := s.d.SSO.AuthURL(ctx, st.SSO.config(), SSORequest{State: state, Nonce: step.Nonce,
		CodeChallenge: PKCEChallenge(step.Verifier), RedirectURI: s.RedirectURI()})
	return SSOStartOutput{URL: u}, err
}

// connectedBefore refuses an account that has no company account of the
// provider connected yet.
func (s *Signin) connectedBefore(ctx context.Context, cfg SSOSettings, id kernel.OwnerID) error {
	issuers, err := s.d.Store.SSOIssuers(ctx, id)
	if err != nil {
		return err
	}
	if cfg.connected(issuers) {
		return nil
	}
	acct, err := s.account(ctx, id)
	if err != nil {
		return err
	}
	return errConnectNeedsSignIn(cfg, acct.Role)
}

// connected reports whether one of the issuers is this provider.
func (c SSOSettings) connected(issuers []string) bool {
	return slices.ContainsFunc(issuers, func(i string) bool { return strings.TrimRight(i, "/") == c.Issuer })
}

// errConnectNeedsSignIn says why a company account can't be connected from
// this sign-in, and what to do. With SSO only, anyone but the owner who signs
// out before one is connected could not sign in again.
func errConnectNeedsSignIn(cfg SSOSettings, role AccountRole) error {
	e := kernel.Forbidden("Connecting %s to your account needs a sign-in from the last 10 minutes.", cfg.Name)
	const again = "Sign in again, then connect it straight away."
	switch {
	case !cfg.Only || role == AccountOwner:
		return e.WithFix(again).WithReason(kernel.ReasonSSOSignInAgain)
	case role == AccountAdmin:
		return e.WithFix("Turn SSO only off and save. %s Then turn SSO only back on.", again).WithReason(kernel.ReasonSSOOnly)
	}
	return e.WithFix("Ask your admin to turn SSO only off first. %s", again).WithReason(kernel.ReasonSSOOnly)
}

// SSOFinish is the provider sending the browser back: the state must be one
// this browser started, the code is redeemed with the verifier, and the ID
// token's nonce must be this attempt's. Returns where to go next.
func (s *Signin) SSOFinish(ctx context.Context, c Client, state, code string) (Grant, string, error) {
	var step ssoStep
	if _, err := s.takeStep(ctx, s.d.Store, StepSSO, state, c.Binding, &step); err != nil {
		return Grant{}, "", err
	}
	st, err := s.settings(ctx, s.d.Store)
	if err != nil {
		return Grant{}, "", err
	}
	if !st.SSO.On || s.d.SSO == nil {
		return Grant{}, "", errSSOOff()
	}
	claims, err := s.d.SSO.Exchange(ctx, st.SSO.config(), code, step.Verifier, s.RedirectURI())
	if err != nil {
		return Grant{}, "", err
	}
	if "https://"+claims.Issuer == googleIssuer {
		claims.Issuer = googleIssuer
	}
	if err := checkClaims(claims, st.SSO.Issuer, step.Nonce); err != nil {
		return Grant{}, "", err
	}
	acct, made, err := s.ssoAccount(ctx, st.SSO, claims, step)
	if err != nil {
		return Grant{}, "", err
	}
	c.signup = made
	g, err := s.open(ctx, c, acct, MethodSSO)
	return g, step.Return, err
}

// checkClaims checks what the adapter can't: that the token is for this
// attempt (nonce) and from the configured issuer. Signature, audience and
// expiry are the adapter's.
func checkClaims(c *SSOClaims, issuer, nonce string) error {
	if c.Nonce == "" || !kernel.SecretEqual(c.Nonce, nonce) {
		return kernel.Unauthorized("the sign-in answer was not for this attempt").WithFix("start signing in again").WithReason(kernel.ReasonSSOOtherAnswer)
	}
	if strings.TrimRight(c.Issuer, "/") != issuer || c.Subject == "" {
		return kernel.Unauthorized("the sign-in answer came from another provider").WithFix("start signing in again").WithReason(kernel.ReasonSSOOtherAnswer)
	}
	return nil
}

// ssoAccount finds the account for the provider's user by issuer and
// subject, never by email alone. A first sign-in links to the account
// signed in in this browser, or makes a new account if the person may join
// and nobody has their email yet, with the role of an invitation that waits
// for them. Roles follow the groups each time.
func (s *Signin) ssoAccount(ctx context.Context, cfg SSOSettings, c *SSOClaims, step ssoStep) (*Account, bool, error) {
	if s.d.Invites != nil {
		release, err := s.d.Invites.HoldMode()
		if err != nil {
			return nil, false, err
		}
		defer release()
	}
	var acct *Account
	made := false
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		id, err := r.SSOAccount(ctx, c.Issuer, c.Subject)
		switch {
		case err == nil:
			acct, err = knownSSO(ctx, r, id, step)
		case kernel.Is(err, kernel.KindNotFound):
			acct, err = s.firstSSO(ctx, r, cfg, c, step)
			made = step.Link == ""
		}
		if err != nil {
			return err
		}
		if acct.Role != AccountOwner {
			if err := cfg.checkJoin(c); err != nil {
				return err
			}
		}
		role, fromSSO := cfg.RoleFor(acct.Role, acct.RoleFromSSO, c.Groups)
		if role != acct.Role || fromSSO != acct.RoleFromSSO {
			acct.Role, acct.RoleFromSSO = role, fromSSO
			return setSigninRole(ctx, r, acct.ID, role, fromSSO)
		}
		return nil
	})
	if err == nil && made {
		s.ssoJoined.Add(1)
		if s.onSSOJoin != nil {
			s.onSSOJoin(ctx, acct.ID, c.Username)
		}
	}
	return acct, made, err
}

// knownSSO is the account that has this company account. Connecting must not
// end in another account than the one open.
func knownSSO(ctx context.Context, r Repo, id kernel.OwnerID, step ssoStep) (*Account, error) {
	if step.Link != "" && id != step.Link {
		return nil, kernel.Conflict("this company account is connected to another account here").
			WithFix("sign out, then sign in with it").WithReason(kernel.ReasonSSOElsewhere)
	}
	return r.Account(ctx, id)
}

// OnSSOJoin sets what runs once a first SSO sign-in made an account, with
// what the company calls the person.
func (s *Signin) OnSSOJoin(f func(ctx context.Context, id kernel.OwnerID, username string)) {
	s.onSSOJoin = f
}

// SSOJoined is how many accounts first SSO sign-ins made since the server
// started (for metrics).
func (s *Signin) SSOJoined() int64 { return s.ssoJoined.Load() }

func (s *Signin) firstSSO(ctx context.Context, r Repo, cfg SSOSettings, c *SSOClaims, step ssoStep) (*Account, error) {
	now := s.d.Clock.Now()
	if step.Link != "" {
		holds, err := signInHolds(ctx, r, step.SignIn, now)
		if err != nil {
			return nil, err
		}
		acct, err := r.Account(ctx, step.Link)
		if err != nil {
			return nil, err
		}
		if !step.MayLink || !holds {
			return nil, errConnectNeedsSignIn(cfg, acct.Role)
		}
		return acct, r.LinkSSO(ctx, c.Issuer, c.Subject, acct.ID, now)
	}
	if s.localMode() {
		return nil, kernel.Conflict("Local mode has no other accounts")
	}
	if err := cfg.checkJoin(c); err != nil {
		return nil, err
	}
	email, err := NormalizeEmail(c.Email)
	if err != nil || !c.EmailVerified {
		return nil, errNoVerifiedEmail()
	}
	// Only a verified address collides; a pending claim by someone else does
	// not block the provider-verified person.
	if there, err := r.AccountByEmail(ctx, email); err == nil {
		return nil, errNotConnected(cfg, there.Role)
	} else if !kernel.Is(err, kernel.KindNotFound) {
		return nil, err
	}
	// The provider verified the address, so it identifies the new account at once.
	acct := &Account{ID: kernel.OwnerID(kernel.NewID("o")), Email: email, Name: kernel.ClipChars(textform.Compose(kernel.ShortName(c.Name)), 128), Role: AccountMember, CreatedAt: now}
	if err := r.CreateSigninAccount(ctx, acct); err != nil {
		return nil, err
	}
	if err := s.useInvite(ctx, r, cfg, acct); err != nil {
		return nil, err
	}
	return acct, r.LinkSSO(ctx, c.Issuer, c.Subject, acct.ID, now)
}

// useInvite uses the invitation that waits for the new account's address, and
// makes the account an admin if it says so. With an admin group the group
// decides (RoleFor).
func (s *Signin) useInvite(ctx context.Context, r Repo, cfg SSOSettings, acct *Account) error {
	if s.d.Invites == nil {
		return nil
	}
	role, err := s.d.Invites.UseInviteTo(ctx, r, acct.Email, acct.ID)
	if err != nil || role != account.RoleAdmin || cfg.AdminGroup != "" {
		return err
	}
	acct.Role = AccountAdmin
	return setSigninRole(ctx, r, acct.ID, AccountAdmin, false)
}

// errNotConnected says how somebody gets into the account that has their
// email already. With SSO only, nobody but the owner has another way in to
// connect it from.
func errNotConnected(cfg SSOSettings, role AccountRole) error {
	e := kernel.Conflict("an account with your email exists already")
	if cfg.Only && role != AccountOwner {
		return e.WithFix("Ask your admin to turn SSO only off first. Then sign in another way and connect %s in Settings → Account.", cfg.Name).
			WithReason(kernel.ReasonSSOOnly)
	}
	return e.WithFix("sign in to it another way, then connect %s in Settings → Account", cfg.Name).WithReason(kernel.ReasonSSOAccountExists)
}

func errSSOOff() error {
	return kernel.Unavailable("company SSO is off on this server").WithFix("sign in another way").WithReason(kernel.ReasonSSOOff)
}

func errMayNotJoin() error {
	return kernel.Forbidden("Your company account may not join this server.").WithFix("ask your admin to allow your email domain or group").
		WithReason(kernel.ReasonSSOMayNotJoin)
}

// errNotCompany refuses a Google account of none of the companies that may
// join. The log says which company it belongs to.
func errNotCompany(hostedDomain string) error {
	e := kernel.Forbidden("This Google account doesn't belong to a company that may join this server.").
		WithFix("sign in with your company's Google account, or ask your admin").WithReason(kernel.ReasonSSONotCompany)
	e.Err = &NotCompanyError{HostedDomain: hostedDomain}
	return e
}

// NotCompanyError says which company domain Google named for a refused
// account; empty for a private account. The words are the provider's.
type NotCompanyError struct{ HostedDomain string }

func (e *NotCompanyError) Error() string {
	return fmt.Sprintf("the account's hosted domain is %q", e.HostedDomain)
}

func errNoVerifiedEmail() error {
	return kernel.Forbidden("Your company account has no verified email.").
		WithFix("ask your admin to verify your email at the provider, then sign in again").WithReason(kernel.ReasonSSONoEmail)
}

func (c SSOSettings) config() SSOConfig {
	return SSOConfig{Issuer: c.Issuer, ClientID: c.ClientID, ClientSecret: c.Secret}
}

// PKCEChallenge is the S256 challenge of a verifier (RFC 7636).
func PKCEChallenge(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// safeReturn keeps a return address only if it is a strictly relative path
// on this server. Browsers drop ASCII control characters (tab, newline)
// from a Location and read a backslash as a slash, so any of them could
// turn "/\t/evil.example" into "//evil.example": all are refused.
func safeReturn(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.ContainsRune(p, '\\') {
		return "/"
	}
	for i := 0; i < len(p); i++ {
		if p[i] < 0x20 || p[i] == 0x7f {
			return "/"
		}
	}
	u, err := url.Parse(p)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || !strings.HasPrefix(u.Path, "/") {
		return "/"
	}
	return p
}
