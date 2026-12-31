package access

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/ipkey"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// signinFailuresPerAccount is how many wrong passwords across addresses an
// account may get before password sign-in backs off. Known-good
// addresses outside home network sign-in and passkeys are not blocked by it. An attacker can keep the
// account-wide backoff running with about six guesses an hour, but passkeys,
// email links, recovery codes and known-good addresses still work. Known-good
// addresses are remembered in memory only, so a restart forgets them.
const signinFailuresPerAccount = 10

// SigninDeps are the ports signing in uses. Passkeys, Mailer and SSO may be
// nil: that method is then unavailable.
type SigninDeps struct {
	HomePassword        *bool
	HomePasswordBlocked bool
	Store               Store
	Clock               kernel.Clock
	Pub                 Publisher
	Passkeys            Passkeys
	Mailer              Mailer
	SSO                 SSO
	// BaseURL is the server's public address, for the SSO redirect and apps.
	BaseURL string
	// WebURL is where people open the web app, for emailed links; empty
	// means BaseURL. It differs when the web app has its own origin (split
	// mode), so a link opens the web app without a detour through the API.
	WebURL string
	// AllowHTTPIssuer accepts an SSO provider without TLS (local trials only).
	AllowHTTPIssuer bool
	// Gate refuses a suspended account (package account); nil lets everyone in.
	Gate Gate
	// Invites checks account invites and accepts them when an emailed link
	// proves the invited address; nil when accounts have no invites.
	Invites Invites
	// Local reports whether the server is in Local mode: other devices
	// connect by approval unless the owner allows home password sign-in.
	// Nil means Public.
	Local func() bool
	// OwnerEmail, when set, is the only address first-run setup may make
	// the owner, after an emailed link proves it (CADENZA_OWNER_EMAIL);
	// normalized. Empty keeps the setup token.
	OwnerEmail string
	// OpenSignup lets any address that proves itself with an emailed code
	// make an account in Public mode (CADENZA_SIGNUP=open); Local mode
	// ignores it.
	OpenSignup bool
}

// Signin implements signing in to Public and Hosted servers:
// passkeys, the email link, recovery codes, the password kept from v0.1,
// company SSO, apps' one-time codes and refresh tokens, devices and the
// security log.
type Signin struct {
	d         SigninDeps
	tries     *attempts
	graces    *refreshGraces
	presses   *presses
	refreshMu sync.Mutex
	// settingsMu makes changes of the sign-in settings take turns: in
	// PostgreSQL two transactions could both read the settings and the later
	// one undo the other. Removing a passkey takes a turn too: whether it may
	// go depends on them. One server writes to a database, so this is enough.
	settingsMu sync.Mutex
	// passwordTurn holds one password check at a time (checkPassword).
	passwordTurn chan struct{}
	out          *outbox
	// appJoins caps open sign-ups the phone app's requests start.
	appJoins appSignups
	// onSignUp runs once an open sign-up made an account (OnSignUp).
	onSignUp func(ctx context.Context, id kernel.OwnerID) error
	// onSSOJoin runs once a first SSO sign-in made an account (OnSSOJoin).
	onSSOJoin func(ctx context.Context, id kernel.OwnerID, username string)
	// onEmailProved runs once somebody proved their address (OnEmailProved).
	onEmailProved func(ctx context.Context, id kernel.OwnerID)
	// ssoJoined counts the accounts first SSO sign-ins made (SSOJoined).
	ssoJoined atomic.Int64
}

// NewSignin returns the sign-in use cases over their ports.
func NewSignin(d SigninDeps) *Signin {
	if d.WebURL == "" {
		d.WebURL = d.BaseURL
	}
	return &Signin{d: d, tries: newAttempts(d.Clock), graces: newRefreshGraces(), presses: newPresses(), out: newOutbox(),
		passwordTurn: make(chan struct{}, 1)}
}

// Client is who is asking to sign in: where from, with what, and what the
// browser already holds.
type Client struct {
	IP        string
	UserAgent string
	// DeviceName is what an app calls itself; a browser leaves it empty and
	// is named from its User-Agent.
	DeviceName string
	// Binding is the browser's sign-in cookie: a step started in a browser
	// finishes only in it.
	Binding string
	// OldToken is a session the browser already had; signing in replaces it.
	OldToken string
	// The provider made a new account during this sign-in.
	signup bool
	// Loopback is a request from the server's own computer, not forwarded.
	Loopback bool
	// Home is a private peer with unambiguous origin, not a setup exemption.
	Home bool
	// Origin is the web origin a browser named on the request (its Origin
	// header), or "".
	Origin string
	// Press is a random number an app makes for one press of Sign in and
	// sends with it, so a repeat of the request is known as one. Joining with
	// an invite link sets it (joinPress).
	Press string
	// token is the one that press leads to (presses).
	token string
}

// Grant is a finished sign-in: a new browser device and its token.
type Grant struct {
	Token        string
	Device       *accessdomain.Device
	NeedsPasskey bool
	// NewOwner is set when this sign-in made the owner (ClaimByEmail).
	NewOwner     bool
	knownBrowser bool
}

// Output is the grant as the API returns it.
func (g Grant) Output() SigninOutput {
	return SigninOutput{Token: g.Token, Expires: kernel.Millis(g.Device.ExpiresAt), NeedsPasskey: g.NeedsPasskey}
}

func (s *Signin) mailReady() bool { return s.d.Mailer != nil && s.d.Mailer.Configured() }

// settings reads the server's sign-in settings, or the defaults.
func (s *Signin) settings(ctx context.Context, r Repo) (Settings, error) {
	raw, err := r.SigninSettings(ctx)
	if kernel.Is(err, kernel.KindNotFound) {
		return DefaultSettings(), nil
	}
	if err != nil {
		return Settings{}, err
	}
	return readSettings(raw)
}

// readSettings reads stored settings; nil are those of a new server.
func readSettings(raw []byte) (Settings, error) {
	st := DefaultSettings()
	if raw == nil {
		return st, nil
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return Settings{}, kernel.Internal(err, "read sign-in settings")
	}
	return st, nil
}

// Methods is what the sign-in page offers to c. A server upgraded from v0.1
// shows the password while its owner has no passkey; in Local mode
// the password is offered only to eligible clients, matching
// PasswordLogin, and a passkey only once the owner has one, so a new
// server never leads with a button that can't work.
func (s *Signin) Methods(ctx context.Context, c Client) (SigninMethods, error) {
	m, _, err := s.methods(ctx, c, false)
	return m, err
}

// SetupMethods also reports whether an owner exists, for the version response.
func (s *Signin) SetupMethods(ctx context.Context, c Client) (SigninMethods, bool, error) {
	return s.methods(ctx, c, true)
}

func (s *Signin) methods(ctx context.Context, c Client, setup bool) (SigninMethods, bool, error) {
	st, err := s.settings(ctx, s.d.Store)
	if err != nil {
		return SigninMethods{}, false, err
	}
	m := st.Methods(s.mailReady())
	m.Passkey = m.Passkey && s.d.Passkeys != nil
	if !setup && m.SSOOnly {
		return m, false, nil
	}
	o, err := s.d.Store.GetOwner(ctx)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return m, false, err
	}
	if m.SSOOnly {
		return m, err == nil, nil
	}
	if err != nil {
		m.Password = false
		if s.localMode() {
			m.Passkey, m.EmailLink, m.EmailCode = false, false, false
		}
		return m, false, nil
	}
	m, err = s.ownerMethods(ctx, s.passwordSource(c, st), o, m)
	return m, true, err
}

func (s *Signin) ownerMethods(ctx context.Context, passwordSource bool, o *accessdomain.Owner, m SigninMethods) (SigninMethods, error) {
	local := s.localMode()
	password := o.PasswordHash != ""
	without := true
	if password || (local && m.Passkey) {
		var err error
		without, err = s.withoutPasskey(ctx, o.ID)
		if err != nil {
			return m, err
		}
	}
	// Until the first passkey, a password set at setup works alone.
	// After that it can only start a two-step sign-in.
	if without {
		m.Password = password && !o.EmailSetup
	} else {
		m.Password = password && m.Password && m.Passkey
	}
	if !local {
		return m, nil
	}
	return s.localMethods(ctx, passwordSource, o.ID, m, without)
}

func (s *Signin) localMethods(ctx context.Context, passwordSource bool, id kernel.OwnerID, m SigninMethods, without bool) (SigninMethods, error) {
	m.Passkey = m.Passkey && !without
	m.Password = m.Password && passwordSource
	if m.EmailLink {
		a, err := s.d.Store.Account(ctx, id)
		if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return m, err
		}
		m.EmailLink = err == nil && a.Email != ""
		m.EmailCode = m.EmailLink
	}
	return m, nil
}

// Open signs in an account that another part of the server has already
// verified (accepting an invite), on a new browser device.
func (s *Signin) Open(ctx context.Context, c Client, id kernel.OwnerID, method string) (Grant, error) {
	acct, err := s.account(ctx, id)
	if err != nil {
		return Grant{}, err
	}
	return s.open(ctx, c, acct, method)
}

// open signs an account in on a new browser device: the browser's old
// session ends (a fresh session id after signing in), the sign-in is
// logged and announced.
func (s *Signin) open(ctx context.Context, c Client, acct *Account, method string) (Grant, error) {
	return s.openWith(ctx, c, method, func(Repo) (*Account, error) { return acct, nil })
}

// A one-time proof and the device it signs in must commit together.
func (s *Signin) openWith(ctx context.Context, c Client, method string, prove func(Repo) (*Account, error)) (Grant, error) {
	var g Grant
	err := s.inTx(ctx, func(r Repo, b *eventlog.Batch) error {
		acct, err := prove(r)
		if err != nil {
			return err
		}
		g, err = s.openBrowser(ctx, r, b, c, acct, method)
		return err
	})
	return s.finishBrowser(ctx, c, g, err)
}

func (s *Signin) finishBrowser(ctx context.Context, c Client, g Grant, err error) (Grant, error) {
	if err != nil {
		return Grant{}, err
	}
	if !c.signup && !g.knownBrowser {
		s.notifySignin(ctx, g.Device)
	}
	s.tries.markKnown(failKey(g.Device.Account, c.IP))
	s.tries.clear(accountFailKey(g.Device.Account))
	return g, nil
}

func (s *Signin) openBrowser(ctx context.Context, r Repo, b *eventlog.Batch, c Client, acct *Account, method string) (Grant, error) {
	if s.disabled(acct) {
		return Grant{}, kernel.Forbidden("this account is suspended").WithFix("ask the server's admins").WithReason(kernel.ReasonSuspended)
	}
	now := s.d.Clock.Now()
	pks, err := r.ListPasskeys(ctx, acct.ID)
	if err != nil {
		return Grant{}, err
	}
	needsPasskey := method == MethodRecovery || len(pks) == 0
	token, same, err := s.newToken(ctx, r, c, acct, now)
	if err != nil {
		return Grant{}, err
	}
	if same != nil {
		return Grant{Token: token, Device: same, knownBrowser: true, NeedsPasskey: needsPasskey}, nil
	}
	d := &accessdomain.Device{ID: kernel.NewID("d"), Account: acct.ID, Kind: accessdomain.DeviceBrowser, Name: c.deviceName(), Where: c.IP,
		Method: method, TokenHash: kernel.HashSecret(token), CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(accessdomain.WebSessionTTL)}
	if method == MethodSSO {
		d.Idle = accessdomain.SSOIdle
		d.ExpiresAt = accessdomain.Until(true, now, d.ExpiresAt)
	}
	d.TokenExpiresAt = d.ExpiresAt
	old, err := s.endOld(ctx, r, b, c.OldToken, now)
	if err != nil {
		return Grant{}, err
	}
	if err := s.addDevice(ctx, r, b, d); err != nil {
		return Grant{}, err
	}
	known := old != nil && old.Kind == accessdomain.DeviceBrowser && old.Account == acct.ID
	return Grant{Token: token, Device: d, knownBrowser: known, NeedsPasskey: needsPasskey}, nil
}

// addDevice stores a new device, logs it and tells the account's apps.
func (s *Signin) addDevice(ctx context.Context, r Repo, b *eventlog.Batch, d *accessdomain.Device) error {
	if err := r.CreateSigninDevice(ctx, d); err != nil {
		return err
	}
	if err := s.log(ctx, r, d.Account, LogSignin, d, ""); err != nil {
		return err
	}
	_, err := b.Append(ctx, r, eventlogdomain.Event{Owner: d.Account, Kind: eventlogdomain.EventDeviceSignedIn, RefID: d.ID, At: d.CreatedAt})
	return err
}

// endOld signs out the session a browser had before signing in again.
// Even an ended session identifies a returning browser for the mail notice.
func (s *Signin) endOld(ctx context.Context, r Repo, b *eventlog.Batch, token string, now time.Time) (*accessdomain.Device, error) {
	if token == "" {
		return nil, nil
	}
	hash := kernel.HashSecret(token)
	old, err := r.GetSigninDeviceByToken(ctx, hash)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, s.endWebSession(ctx, r, hash)
	}
	if err != nil {
		return nil, err
	}
	if old.EndedAt != nil {
		return old, nil
	}
	if err := r.LockOwner(ctx, old.Account); err != nil {
		return nil, err
	}
	if ended, err := r.EndSigninDevice(ctx, old.Account, old.ID, now); err != nil || !ended {
		return old, err
	}
	return old, s.tellEnded(ctx, r, b, old.Account, old.ID)
}

func (s *Signin) withoutPasskey(ctx context.Context, account kernel.OwnerID) (bool, error) {
	pks, err := s.d.Store.ListPasskeys(ctx, account)
	return len(pks) == 0, err
}

// inTx runs fn in one transaction whose events reach the live bus after it commits.
func (s *Signin) inTx(ctx context.Context, fn func(Repo, *eventlog.Batch) error) error {
	batch := s.d.Pub.Batch()
	return eventlog.InTx(ctx, batch, s.d.Store.InTx, func(r Repo) error { return fn(r, batch) })
}

func (s *Signin) log(ctx context.Context, r Repo, account kernel.OwnerID, kind string, d *accessdomain.Device, detail string) error {
	e := &SecurityEntry{ID: kernel.NewID("sl"), Account: account, At: s.d.Clock.Now(), Kind: kind, Detail: detail}
	if d != nil {
		e.Method, e.Device, e.Where = d.Method, d.Name, d.Where
	}
	return r.AppendSecurity(ctx, e)
}

// fail records a failed sign-in for an account, counts it, and returns
// cause (or the error writing the record).
func (s *Signin) fail(ctx context.Context, acct *Account, c Client, method string, cause error) error {
	s.tries.fail(failKey(acct.ID, c.IP))
	if method == MethodPassword {
		s.tries.fail(accountFailKey(acct.ID))
	}
	e := &SecurityEntry{ID: kernel.NewID("sl"), Account: acct.ID, At: s.d.Clock.Now(), Kind: LogSigninFailed,
		Method: method, Device: c.deviceName(), Where: c.IP}
	if err := s.d.Store.AppendSecurity(ctx, e); err != nil {
		return err
	}
	return cause
}

// deviceName is the name the signed-in device is listed by.
func (c Client) deviceName() string {
	if name := clipName(c.DeviceName); name != "" {
		return name
	}
	return accessdomain.DeviceName(c.UserAgent)
}

// addressSlowed reports whether this account + address must wait before its
// next try (used for passkeys and every method's per-address backoff).
func (s *Signin) addressSlowed(account kernel.OwnerID, ip string) time.Duration {
	return s.tries.waiting(failKey(account, ip))
}

// passwordSlowed adds an account-wide backoff for passwords after wrong
// guesses from many addresses. A home network address may represent an entire
// Docker bridge, so only other known-good addresses are exempt. The
// limit is a backoff that ends rather than a hard lockout.
func (s *Signin) passwordSlowed(account kernel.OwnerID, c Client) time.Duration {
	key := failKey(account, c.IP)
	home := s.localMode() && !c.Loopback
	if wait := s.tries.waiting(key); wait > 0 || (!home && s.tries.isKnown(key)) {
		return wait
	}
	return s.tries.waitingAfter(accountFailKey(account), accountBackoffAfter)
}

func accountBackoffAfter(n int) time.Duration {
	if n < signinFailuresPerAccount {
		return 0
	}
	return backoffAfter(n - signinFailuresPerAccount + freeFailures)
}

func failKey(account kernel.OwnerID, ip string) string {
	return "fail:" + string(account) + "@" + ipkey.Key(ip)
}

func accountFailKey(account kernel.OwnerID) string { return "fail-account:" + string(account) }

// account returns an account, which must exist.
func (s *Signin) account(ctx context.Context, id kernel.OwnerID) (*Account, error) {
	return s.d.Store.Account(ctx, id)
}

// Only SSO can confirm an admin role the provider gave. A local role stays.
func (s *Signin) allowed(ctx context.Context, r Repo, acct *Account, method string) error {
	st, err := s.settings(ctx, r)
	if err != nil {
		return err
	}
	if !st.Allows(method, acct.Role) || s.disabled(acct) {
		return kernel.Forbidden("this server does not allow signing in this way").WithFix("use the sign-in your admin set up")
	}
	if acct.Role != AccountAdmin || !acct.RoleFromSSO {
		return nil
	}
	acct.Role, acct.RoleFromSSO = AccountMember, false
	return setSigninRole(ctx, r, acct.ID, AccountMember, false)
}

// setSigninRole changes a role under the account's lock, which what an admin
// does holds until it is stored: that is before the change, or refused after.
func setSigninRole(ctx context.Context, r Repo, id kernel.OwnerID, role AccountRole, fromSSO bool) error {
	if err := r.LockOwner(ctx, id); err != nil {
		return err
	}
	return r.SetSigninRole(ctx, id, role, fromSSO)
}
