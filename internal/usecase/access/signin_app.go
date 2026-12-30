package access

import (
	"context"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/net/idna"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// The custom schemes the apps register: the phone app's, and that of its
// development build, which installs beside it.
const (
	AppScheme    = "cadenza"
	DevAppScheme = "cadenza-dev"
)

// RefreshGrace is how long an app may replay the refresh token it just
// rotated: a lost response is retried with the old token, and within this
// window it gets the same new tokens instead of being treated as theft.
const RefreshGrace = 60 * time.Second

// refreshGrace keeps the tokens a rotation returned so an immediate replay
// of the old token returns the same answer. A newer rotation for the device
// forgets older entries, so an older token is still refused.
type refreshGrace struct {
	out      AppTokenOutput
	until    time.Time
	deviceID string
}

type refreshGraces struct {
	mu      sync.Mutex
	entries map[string]refreshGrace
}

func newRefreshGraces() *refreshGraces {
	return &refreshGraces{entries: map[string]refreshGrace{}}
}

func (g *refreshGraces) remember(deviceID, oldHash string, out AppTokenOutput, now, until time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for hash, e := range g.entries {
		if e.deviceID == deviceID || !now.Before(e.until) {
			delete(g.entries, hash)
		}
	}
	g.entries[oldHash] = refreshGrace{out: out, until: until, deviceID: deviceID}
}

func (g *refreshGraces) lookup(oldHash string, now time.Time) (AppTokenOutput, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	e, ok := g.entries[oldHash]
	if !ok {
		return AppTokenOutput{}, false
	}
	if !now.Before(e.until) {
		delete(g.entries, oldHash)
		return AppTokenOutput{}, false
	}
	return e.out, true
}

// appCode is what an app's one-time code keeps until the app redeems it.
type appCode struct {
	Challenge string `json:"challenge"`
	Method    string `json:"method"`
	// Parent is the sign-in the code was minted from (Device.Parent).
	Parent string `json:"parent"`
	// Until caps the app's sign-in at its parent's when that is SSO's.
	Until int64 `json:"until,omitempty"`
	// Origin is the web app the code was handed to (an https redirect): only
	// a request from that origin may redeem it.
	Origin string `json:"origin,omitempty"`
}

// AppCode hands the browser's sign-in to the app that opened it: a one-time
// code, valid a minute, that only the holder of the app's verifier can
// redeem. The redirect goes to the app's scheme or to this server
// (an App Link).
func (s *Signin) AppCode(ctx context.Context, p *accessdomain.Principal, in AppCodeInput) (AppCodeOutput, error) {
	if len(in.Challenge) != 43 {
		return AppCodeOutput{}, kernel.Invalid("the challenge must be a base64url SHA-256").WithFix("send base64url(SHA-256(verifier))")
	}
	u, err := url.Parse(in.Redirect)
	webOrigin, web := s.webAppOrigin(u)
	if err != nil || (!s.appRedirect(u) && !web) {
		return AppCodeOutput{}, kernel.Invalid("the app can't be reached at %q", in.Redirect).
			WithFix("use cadenza://signin, %s, or an https address of the web app", appLinkPath)
	}
	parent, parentID, err := appParent(ctx, s.d.Store, p)
	if err != nil {
		return AppCodeOutput{}, err
	}
	ac := appCode{Challenge: in.Challenge, Method: p.Method, Parent: parentID}
	if web && !s.appRedirect(u) {
		ac.Origin = webOrigin
	}
	if parent != nil && parent.Method == MethodSSO {
		ac.Until = kernel.Millis(parent.ExpiresAt)
	}
	code, err := s.newStep(ctx, StepAppCode, p.Owner, "", ac, appCodeTTL)
	if err != nil {
		return AppCodeOutput{}, err
	}
	q := u.Query()
	q.Set("code", code)
	u.RawQuery = q.Encode()
	return AppCodeOutput{URL: u.String()}, nil
}

// webAppOrigin reports whether u is where a web app on another origin takes
// a sign-in back (a web app with several servers): an https address with no
// credentials or fragment, or plain http on this computer for development,
// never on this server's own origin (where a signed file could read the
// code). A browser names its origin in ASCII, so a host with other letters is
// refused: the browser could read it as another host than it was checked as.
// The code it gets works only from that origin, with the app's verifier,
// after the person confirmed that origin.
func (s *Signin) webAppOrigin(u *url.URL) (string, bool) {
	if u == nil || u.User != nil || u.Fragment != "" || u.Host == "" || u.Opaque != "" {
		return "", false
	}
	o, ok := canonicalOrigin(u)
	if !ok || !ascii(u.Host) {
		return "", false
	}
	for _, own := range []string{s.d.BaseURL, s.d.WebURL} {
		if b, err := url.Parse(own); err == nil && b.Host != "" && sameOrigin(o, b) {
			return "", false
		}
	}
	switch o.scheme {
	case "https":
	case "http":
		if !loopbackHost(o.host) {
			return "", false
		}
	default:
		return "", false
	}
	return o.String(), true
}

// origin is a browser origin in its canonical form: lowercase scheme and
// host, no trailing dot, and no port when it is the scheme's default, as
// a browser's Origin header has it.
type origin struct{ scheme, host, port string }

func (o origin) String() string {
	h := o.host
	if strings.Contains(h, ":") {
		h = "[" + h + "]"
	}
	if o.port != "" {
		h += ":" + o.port
	}
	return o.scheme + "://" + h
}

func ascii(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r > unicode.MaxASCII }) < 0
}

// canonicalHost is host as a browser writes it: lowercase, no trailing dot,
// an international name in its xn-- form and an IPv6 address in its short
// one. False for an IPv4 address written any way but four plain numbers,
// which a browser would rewrite.
func canonicalHost(host string) (string, bool) {
	if !ascii(host) {
		var err error
		if host, err = idna.Lookup.ToASCII(host); err != nil {
			return "", false
		}
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	last := host[strings.LastIndexByte(host, '.')+1:]
	if strings.Contains(host, ":") || numeric(last) {
		addr, err := netip.ParseAddr(host)
		return addr.String(), err == nil
	}
	return host, host != ""
}

// numeric reports whether a host's last label makes a browser read the host
// as an IPv4 address: digits, or 0x and hex digits.
func numeric(label string) bool {
	if hex, ok := strings.CutPrefix(label, "0x"); ok {
		return strings.Trim(hex, "0123456789abcdef") == ""
	}
	return label != "" && strings.Trim(label, "0123456789") == ""
}

// canonicalOrigin is u's origin; false for a host or port that is empty or
// invalid.
func canonicalOrigin(u *url.URL) (origin, bool) {
	host, ok := canonicalHost(u.Hostname())
	o := origin{scheme: strings.ToLower(u.Scheme), host: host, port: u.Port()}
	if !ok || strings.HasSuffix(u.Host, ":") {
		return origin{}, false
	}
	if o.port != "" {
		n, err := strconv.Atoi(o.port)
		if err != nil || n <= 0 || n > 65535 {
			return origin{}, false
		}
		o.port = strconv.Itoa(n)
	}
	if (o.scheme == "https" && o.port == "443") || (o.scheme == "http" && o.port == "80") {
		o.port = ""
	}
	return o, true
}

// sameOrigin reports whether o is base's origin, counting every loopback
// name for the same port as one (localhost, 127.0.0.1 and ::1 reach the
// same server).
func sameOrigin(o origin, base *url.URL) bool {
	b, ok := canonicalOrigin(base)
	if !ok || b.scheme != o.scheme || b.port != o.port {
		return false
	}
	return b.host == o.host || (loopbackHost(b.host) && loopbackHost(o.host))
}

func loopbackHost(h string) bool { return h == "localhost" || h == "127.0.0.1" || h == "::1" }

// appLinkPath is the one web path that hands a sign-in back to the app. Any
// other path on this server (a signed file link, for example) could run
// script on the server's own origin and read the code appended to it.
const appLinkPath = "/app/signin"

func (s *Signin) appRedirect(u *url.URL) bool {
	if u.User != nil || u.Fragment != "" || u.RawPath != "" {
		return false
	}
	if u.Scheme == AppScheme || u.Scheme == DevAppScheme {
		return u.Host == "signin" && u.Path == ""
	}
	base, err := url.Parse(s.d.BaseURL)
	return err == nil && u.Scheme == "https" && u.Host == base.Host && u.Path == appLinkPath
}

// AppToken redeems an app's one-time code or renews its sign-in.
func (s *Signin) AppToken(ctx context.Context, c Client, in AppTokenInput) (AppTokenOutput, error) {
	c.DeviceName = in.DeviceName
	switch in.Grant {
	case GrantCode:
		return s.redeemCode(ctx, c, in)
	case GrantRefresh:
		return s.refresh(ctx, in.RefreshToken)
	case GrantEmailCode:
		return s.emailCodeApp(ctx, c, in)
	}
	return AppTokenOutput{}, kernel.Invalid("unknown grant %q", in.Grant).WithFix("use authorization_code, email_code or refresh_token")
}

// emailCodeApp signs an app in with the code from an email it asked for
// (EmailLink with app true): the app holds the attempt id, so the code
// works only there, whatever device reads the email.
func (s *Signin) emailCodeApp(ctx context.Context, c Client, in AppTokenInput) (AppTokenOutput, error) {
	if err := checkAppKey(in.AppKey); err != nil {
		return AppTokenOutput{}, err
	}
	var out AppTokenOutput
	var device *accessdomain.Device
	t := codeTry{purpose: CodeSignin, attempt: in.Attempt, code: in.Code, appKey: in.AppKey}
	_, err := s.checkEmailCode(ctx, c, t, func(r Repo, b *eventlog.Batch, acct *Account, _ bool) error {
		var err error
		out, device, err = s.mintApp(ctx, r, b, c, acct.ID, appCode{Method: MethodEmail})
		return err
	})
	if err != nil {
		return AppTokenOutput{}, err
	}
	s.notifySignin(ctx, device)
	return out, nil
}

func (s *Signin) redeemCode(ctx context.Context, c Client, in AppTokenInput) (AppTokenOutput, error) {
	var out AppTokenOutput
	var device *accessdomain.Device
	err := s.inTx(ctx, func(r Repo, b *eventlog.Batch) error {
		var ac appCode
		st, err := s.takeStep(ctx, r, StepAppCode, in.Code, "", &ac)
		if err != nil {
			return err
		}
		if !kernel.SecretEqual(PKCEChallenge(in.Verifier), ac.Challenge) || (ac.Origin != "" && c.Origin != ac.Origin) {
			return errSigninStep()
		}
		if s.d.Gate != nil && s.d.Gate.Suspended(st.Account) {
			return errSigninStep()
		}
		out, device, err = s.mintApp(ctx, r, b, c, st.Account, ac)
		return err
	})
	if err != nil {
		return AppTokenOutput{}, signinStepError(err)
	}
	s.notifySignin(ctx, device)
	return out, nil
}

// mintApp signs an app in for account: a new app device with its access
// and refresh tokens. ac says how the sign-in was proved, and the browser
// sign-in it came from, if any.
func (s *Signin) mintApp(ctx context.Context, r Repo, b *eventlog.Batch, c Client, account kernel.OwnerID, ac appCode) (AppTokenOutput, *accessdomain.Device, error) {
	now := s.d.Clock.Now()
	name := clipName(c.DeviceName)
	if name == "" {
		name = "Cadenza app"
	}
	d := &accessdomain.Device{ID: kernel.NewID("d"), Account: account, Kind: accessdomain.DeviceApp, Name: name, Where: c.IP, Method: ac.Method,
		CreatedAt: now, LastUsedAt: now, ExpiresAt: accessdomain.Until(ac.Method == MethodSSO, now, now.Add(accessdomain.AppRefreshTTL)),
		Parent: ac.Parent}
	if ac.Method == MethodSSO {
		d.Idle = accessdomain.SSOIdle
		if until := time.UnixMilli(ac.Until); ac.Until > 0 && until.Before(d.ExpiresAt) {
			d.ExpiresAt = until
		}
	}
	access, refresh := kernel.NewSecret(accessdomain.PrefixAppAccess), kernel.NewSecret(accessdomain.PrefixRefresh)
	d.TokenHash, d.TokenExpiresAt = kernel.HashSecret(access), now.Add(accessdomain.AppAccessTTL)
	if err := s.addDevice(ctx, r, b, d); err != nil {
		return AppTokenOutput{}, nil, err
	}
	err := r.CreateRefreshToken(ctx, &RefreshToken{TokenHash: kernel.HashSecret(refresh), DeviceID: d.ID, Account: d.Account,
		CreatedAt: now, ExpiresAt: d.ExpiresAt})
	return AppTokenOutput{AccessToken: access, Expires: kernel.Millis(d.TokenExpiresAt),
		ExpiresIn: int(accessdomain.AppAccessTTL / time.Second), RefreshToken: refresh}, d, err
}

// refresh renews an app's sign-in. Each refresh token works once; using one
// again means it was copied, so the device is signed out everywhere.
// A phone that retries with the old token within RefreshGrace after its
// rotation gets the same new tokens back.
func (s *Signin) refresh(ctx context.Context, token string) (AppTokenOutput, error) {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	now := s.d.Clock.Now()
	access, next := kernel.NewSecret(accessdomain.PrefixAppAccess), kernel.NewSecret(accessdomain.PrefixRefresh)
	out := AppTokenOutput{AccessToken: access, Expires: kernel.Millis(now.Add(accessdomain.AppAccessTTL)),
		ExpiresIn: int(accessdomain.AppAccessTTL / time.Second), RefreshToken: next}
	oldHash := kernel.HashSecret(token)
	var reused *RefreshToken
	var rotatedDevice, rotatedHash string
	rotated := false
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		rt, err := r.GetRefreshToken(ctx, oldHash)
		if kernel.Is(err, kernel.KindNotFound) {
			return kernel.Unauthorized("this sign-in is not known here").WithFix("sign in again")
		}
		if err != nil {
			return err
		}
		fresh, err := r.UseRefreshToken(ctx, rt.TokenHash, now)
		if err != nil {
			return err
		}
		if !fresh {
			if cached, ok := s.graces.lookup(rt.TokenHash, now); ok && s.graceDeviceLive(ctx, r, rt, now) {
				out = cached
				out.ExpiresIn = int((cached.Expires - kernel.Millis(now)) / 1000)
				return nil
			}
			reused = rt
			return nil
		}
		if err := s.renew(ctx, r, rt, kernel.HashSecret(access), kernel.HashSecret(next)); err != nil {
			return err
		}
		rotated, rotatedDevice, rotatedHash = true, rt.DeviceID, rt.TokenHash
		return nil
	})
	if err != nil {
		return AppTokenOutput{}, err
	}
	if rotated {
		s.graces.remember(rotatedDevice, rotatedHash, out, now, now.Add(RefreshGrace))
	}
	if reused == nil {
		return out, nil
	}
	if err := s.inTx(ctx, func(r Repo, b *eventlog.Batch) error { return s.reuse(ctx, r, b, reused) }); err != nil {
		return AppTokenOutput{}, err
	}
	return AppTokenOutput{}, kernel.Unauthorized("this sign-in was used twice, so the device was signed out").
		WithFix("sign in again; if you didn't copy the app's data, check Settings → Security log")
}

// graceDeviceLive reports whether a replayed rotation still belongs to a
// live device with a live parent and account.
func (s *Signin) graceDeviceLive(ctx context.Context, r Repo, rt *RefreshToken, now time.Time) bool {
	if !now.Before(rt.ExpiresAt) {
		return false
	}
	d, err := r.GetSigninDevice(ctx, rt.DeviceID)
	if err != nil || d.Account != rt.Account || !d.SignedIn(now) {
		return false
	}
	if err := parentSignedIn(ctx, r, d, now); err != nil {
		return false
	}
	return s.d.Gate == nil || !s.d.Gate.Suspended(d.Account)
}

// renew gives a live device a new access token and the next refresh token.
func (s *Signin) renew(ctx context.Context, r Repo, rt *RefreshToken, accessHash, nextHash string) error {
	now := s.d.Clock.Now()
	d, err := r.GetSigninDevice(ctx, rt.DeviceID)
	if err != nil {
		return err
	}
	d.TokenExpiresAt = now.Add(accessdomain.AppAccessTTL) // the old access token's expiry doesn't matter here
	if err := d.Check(now); err != nil || !now.Before(rt.ExpiresAt) {
		return kernel.Unauthorized("this sign-in ended").WithFix("sign in again")
	}
	if err := parentSignedIn(ctx, r, d, now); err != nil {
		return err
	}
	if s.d.Gate != nil && s.d.Gate.Suspended(d.Account) {
		return kernel.Forbidden("this account is suspended").WithFix("ask the server's admins")
	}
	// An SSO sign-in never renews past its cap: after it the provider is
	// asked again whether the person still belongs. A phone approved by code
	// ends with the sign-in that approved it.
	expires := accessdomain.Until(d.Method == MethodSSO, d.CreatedAt, now.Add(accessdomain.AppRefreshTTL))
	if (d.Method == MethodSSO || d.ApprovedBy != "") && expires.After(d.ExpiresAt) {
		expires = d.ExpiresAt
	}
	ok, err := r.RenewSigninDevice(ctx, DeviceRenewal{ID: d.ID, TokenHash: accessHash, TokenExpiresAt: d.TokenExpiresAt,
		ExpiresAt: expires, At: now})
	if err != nil || !ok {
		return orEnded(err)
	}
	return r.CreateRefreshToken(ctx, &RefreshToken{TokenHash: nextHash, DeviceID: d.ID, Account: d.Account, CreatedAt: now,
		ExpiresAt: expires})
}

// reuse signs the device out and logs the reuse.
func (s *Signin) reuse(ctx context.Context, r Repo, b *eventlog.Batch, rt *RefreshToken) error {
	if err := r.LockOwner(ctx, rt.Account); err != nil {
		return err
	}
	d, err := r.GetSigninDevice(ctx, rt.DeviceID)
	if err != nil {
		return err
	}
	if _, err := r.EndSigninDevice(ctx, rt.Account, rt.DeviceID, s.d.Clock.Now()); err != nil {
		return err
	}
	if err := s.log(ctx, r, rt.Account, LogTokenReuse, d, "the device was signed out"); err != nil {
		return err
	}
	return s.tellEnded(ctx, r, b, rt.Account, rt.DeviceID)
}

func orEnded(err error) error {
	if err != nil {
		return err
	}
	return kernel.Unauthorized("this sign-in ended").WithFix("sign in again")
}
