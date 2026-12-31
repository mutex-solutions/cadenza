package access

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// ownerWays is what the server's owner has to sign in with on this server,
// apart from what the settings allow.
type ownerWays struct {
	owner    kernel.OwnerID
	passkey  bool // has one, and this server's address can use passkeys
	password bool // works alone (passwordAfterCheck)
	email    bool // has a confirmed address, and email is set up
	issuers  []string
}

// ownerWays reads them in r's transaction; nil while there is no owner, and in
// Local mode, where a device is approved on the server itself.
func (s *Signin) ownerWays(ctx context.Context, r Repo) (*ownerWays, error) {
	if s.localMode() {
		return nil, nil
	}
	o, err := r.GetOwner(ctx)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pks, err := r.ListPasskeys(ctx, o.ID)
	if err != nil {
		return nil, err
	}
	acct, err := r.Account(ctx, o.ID)
	if err != nil {
		return nil, err
	}
	w := &ownerWays{owner: o.ID, passkey: len(pks) > 0 && s.d.Passkeys != nil, email: acct.Email != "" && s.mailReady(),
		password: o.PasswordHash != "" && !o.EmailSetup && len(pks) == 0}
	if s.d.SSO != nil {
		w.issuers, err = r.SSOIssuers(ctx, o.ID)
	}
	return w, err
}

// own reports whether the owner can sign in without the company.
func (w *ownerWays) own(st Settings) bool {
	return w.password || w.passkey && st.Allows(MethodPasskey, AccountOwner) || w.email && st.Allows(MethodEmail, AccountOwner)
}

func (w *ownerWays) any(st Settings) bool {
	return w.own(st) || st.SSO.On && st.SSO.connected(w.issuers)
}

// takesAway reports whether next lacks a way to sign in that s has. SSO only
// counts both ways: while it is on, the owner may use every other one.
func (s Settings) takesAway(next Settings) bool {
	return s.Passkey && !next.Passkey || s.EmailLink && !next.EmailLink || s.SSO.Only != next.SSO.Only ||
		s.SSO.On && (!next.SSO.On || s.SSO.Issuer != next.SSO.Issuer)
}

// apply is Apply, and refuses a change that takes away the owner's last
// working way to sign in, or that asks everybody for company SSO while the
// owner has no way of their own for when the provider is down. An owner who
// has no way in already stops no change.
func (s *Signin) apply(ctx context.Context, r Repo, cur Settings, in SigninSettings) (Settings, error) {
	next, err := cur.Apply(in, s.d.AllowHTTPIssuer)
	if err != nil || !cur.takesAway(next) {
		return next, err
	}
	w, err := s.ownerWays(ctx, r)
	if err != nil {
		return cur, err
	}
	onlyNow := next.SSO.Only && !cur.SSO.Only
	if w != nil && w.any(cur) && (!w.any(next) || onlyNow && !w.own(next)) {
		return cur, errOwnersLastWay()
	}
	return next, nil
}

// checkPasskeyGone refuses, in the transaction that removed a passkey of
// account, when it was the owner's last working way to sign in.
func (s *Signin) checkPasskeyGone(ctx context.Context, r Repo, account kernel.OwnerID) error {
	w, err := s.ownerWays(ctx, r)
	if err != nil || w == nil || w.owner != account || s.d.Passkeys == nil {
		return err
	}
	st, err := s.settings(ctx, r)
	if err != nil {
		return err
	}
	if st.Allows(MethodPasskey, AccountOwner) && !w.any(st) {
		return errOwnersLastWay()
	}
	return nil
}

func errOwnersLastWay() error { return kernel.Invalid("Add a passkey or a password first.") }
