package access

import (
	"context"
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// AppScheme is the custom scheme the apps register (R51).
const AppScheme = "cadenza"

// appCode is what an app's one-time code keeps until the app redeems it.
type appCode struct {
	Challenge string `json:"challenge"`
	Method    string `json:"method"`
}

// AppCode hands the browser's sign-in to the app that opened it: a one-time
// code, valid a minute, that only the holder of the app's verifier can
// redeem (R51). The redirect goes to the app's scheme or to this server
// (an App Link).
func (s *Signin) AppCode(ctx context.Context, p *accessdomain.Principal, in spec.AppCodeInput) (spec.AppCodeOutput, error) {
	if len(in.Challenge) != 43 {
		return spec.AppCodeOutput{}, kernel.Invalid("the challenge must be a base64url SHA-256").WithFix("send base64url(SHA-256(verifier))")
	}
	u, err := url.Parse(in.Redirect)
	if err != nil || !s.appRedirect(u) {
		return spec.AppCodeOutput{}, kernel.Invalid("the app can't be reached at %q", in.Redirect).
			WithFix("use cadenza:// or a link on this server")
	}
	code, err := s.newStep(ctx, StepAppCode, p.Owner, "", appCode{Challenge: in.Challenge, Method: p.Method}, appCodeTTL)
	if err != nil {
		return spec.AppCodeOutput{}, err
	}
	q := u.Query()
	q.Set("code", code)
	u.RawQuery = q.Encode()
	return spec.AppCodeOutput{URL: u.String()}, nil
}

func (s *Signin) appRedirect(u *url.URL) bool {
	if u.Scheme == AppScheme {
		return true
	}
	base, err := url.Parse(s.d.BaseURL)
	return err == nil && u.Scheme == "https" && u.Host == base.Host
}

// AppToken redeems an app's one-time code or renews its sign-in.
func (s *Signin) AppToken(ctx context.Context, c Client, in spec.AppTokenInput) (spec.AppTokenOutput, error) {
	switch in.Grant {
	case spec.GrantCode:
		return s.redeemCode(ctx, c, in)
	case spec.GrantRefresh:
		return s.refresh(ctx, in.RefreshToken)
	}
	return spec.AppTokenOutput{}, kernel.Invalid("unknown grant %q", in.Grant).WithFix("use authorization_code or refresh_token")
}

func (s *Signin) redeemCode(ctx context.Context, c Client, in spec.AppTokenInput) (spec.AppTokenOutput, error) {
	var ac appCode
	st, err := s.takeStep(ctx, s.d.Store, StepAppCode, in.Code, "", &ac)
	if err != nil {
		return spec.AppTokenOutput{}, err
	}
	if !kernel.SecretEqual(PKCEChallenge(in.Verifier), ac.Challenge) {
		return spec.AppTokenOutput{}, kernel.Unauthorized("this code was issued to another app").WithFix("start signing in again from the app")
	}
	now := s.d.Clock.Now()
	name := clip(strings.TrimSpace(in.DeviceName), 64)
	if name == "" {
		name = "Cadenza app"
	}
	d := &accessdomain.Device{ID: kernel.NewID("d"), Account: st.Account, Kind: accessdomain.DeviceApp, Name: name, Where: c.IP, Method: ac.Method,
		CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(accessdomain.AppRefreshTTL)}
	if ac.Method == spec.MethodSSO {
		d.Idle = accessdomain.SSOIdle
	}
	access, refresh := kernel.NewSecret(accessdomain.PrefixAppAccess), kernel.NewSecret(accessdomain.PrefixRefresh)
	d.TokenHash, d.TokenExpiresAt = kernel.HashSecret(access), now.Add(accessdomain.AppAccessTTL)
	err = s.inTx(ctx, func(r Repo, b *eventlog.Batch) error {
		if err := s.addDevice(ctx, r, b, d); err != nil {
			return err
		}
		return r.CreateRefreshToken(ctx, &RefreshToken{TokenHash: kernel.HashSecret(refresh), DeviceID: d.ID, Account: d.Account,
			CreatedAt: now, ExpiresAt: d.ExpiresAt})
	})
	return spec.AppTokenOutput{AccessToken: access, Expires: kernel.Millis(d.TokenExpiresAt), RefreshToken: refresh}, err
}

// refresh renews an app's sign-in. Each refresh token works once; using one
// again means it was copied, so the device is signed out everywhere (R51).
func (s *Signin) refresh(ctx context.Context, token string) (spec.AppTokenOutput, error) {
	now := s.d.Clock.Now()
	access, next := kernel.NewSecret(accessdomain.PrefixAppAccess), kernel.NewSecret(accessdomain.PrefixRefresh)
	out := spec.AppTokenOutput{AccessToken: access, Expires: kernel.Millis(now.Add(accessdomain.AppAccessTTL)), RefreshToken: next}
	var reused *RefreshToken
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		rt, err := r.GetRefreshToken(ctx, kernel.HashSecret(token))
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
			reused = rt
			return nil
		}
		return s.renew(ctx, r, rt, kernel.HashSecret(access), kernel.HashSecret(next))
	})
	if err != nil || reused == nil {
		return out, err
	}
	if err := s.d.Store.InTx(ctx, func(r Repo) error { return s.reuse(ctx, r, reused) }); err != nil {
		return spec.AppTokenOutput{}, err
	}
	return spec.AppTokenOutput{}, kernel.Unauthorized("this sign-in was used twice, so the device was signed out").
		WithFix("sign in again; if you didn't copy the app's data, check Settings → Security log")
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
	ok, err := r.RenewSigninDevice(ctx, DeviceRenewal{ID: d.ID, TokenHash: accessHash, TokenExpiresAt: d.TokenExpiresAt,
		ExpiresAt: now.Add(accessdomain.AppRefreshTTL), At: now})
	if err != nil || !ok {
		return orEnded(err)
	}
	return r.CreateRefreshToken(ctx, &RefreshToken{TokenHash: nextHash, DeviceID: d.ID, Account: d.Account, CreatedAt: now,
		ExpiresAt: now.Add(accessdomain.AppRefreshTTL)})
}

// reuse signs the device out and logs the reuse.
func (s *Signin) reuse(ctx context.Context, r Repo, rt *RefreshToken) error {
	d, err := r.GetSigninDevice(ctx, rt.DeviceID)
	if err != nil {
		return err
	}
	if _, err := r.EndSigninDevice(ctx, rt.Account, rt.DeviceID, s.d.Clock.Now()); err != nil {
		return err
	}
	return s.log(ctx, r, rt.Account, spec.LogTokenReuse, d, "the device was signed out")
}

func orEnded(err error) error {
	if err != nil {
		return err
	}
	return kernel.Unauthorized("this sign-in ended").WithFix("sign in again")
}
