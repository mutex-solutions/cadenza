package access

import (
	"bytes"
	"context"
	"encoding/base64"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// passkeyAdd is what a passkey-add step keeps between its two halves.
type passkeyAdd struct {
	State []byte `json:"state"`
	Name  string `json:"name"`
}

func errNoPasskeys() error {
	return kernel.Unavailable("passkeys are not set up on this server").WithFix("ask your admin to set CADENZA_PUBLIC_URL to the address you open")
}

// PasskeyLoginStart begins signing in with any passkey of this server.
func (s *Signin) PasskeyLoginStart(ctx context.Context) (CeremonyOutput, error) {
	if s.d.Passkeys == nil {
		return CeremonyOutput{}, errNoPasskeys()
	}
	opts, state, err := s.d.Passkeys.BeginLogin()
	if err != nil {
		return CeremonyOutput{}, err
	}
	id, err := s.newStep(ctx, StepPasskeyLogin, "", "", state, stepLifetimeShort)
	return CeremonyOutput{CeremonyID: id, Options: opts}, err
}

// PasskeyLoginFinish checks the browser's answer and signs its account in.
func (s *Signin) PasskeyLoginFinish(ctx context.Context, c Client, in CeremonyInput) (Grant, error) {
	if s.d.Passkeys == nil {
		return Grant{}, errNoPasskeys()
	}
	var failed *Account
	var answered error // the passkey's own refusal, which says nothing of the account
	g, err := s.openWith(ctx, c, MethodPasskey, func(r Repo) (*Account, error) {
		var state []byte
		if _, err := s.takeStep(ctx, r, StepPasskeyLogin, in.CeremonyID, "", &state); err != nil {
			return nil, err
		}
		var acct *Account
		used, err := s.d.Passkeys.FinishLogin(state, in.Response, func(handle, credID []byte) (PasskeyUser, error) {
			u, a, err := s.passkeyOwner(ctx, r, c.IP, handle, credID)
			acct = a
			return u, err
		})
		if err != nil {
			failed, answered = acct, err
			return nil, err
		}
		if err := s.allowed(ctx, r, acct, MethodPasskey); err != nil {
			return nil, err
		}
		used.LastUsedAt = s.d.Clock.Now()
		return acct, r.UsePasskey(ctx, used)
	})
	if failed != nil {
		return Grant{}, s.fail(ctx, failed, c, MethodPasskey, err)
	}
	if answered != nil {
		return Grant{}, answered
	}
	return g, signinStepError(err)
}

// passkeyOwner finds the account a passkey belongs to, checking that the
// browser's user handle names the same account.
func (s *Signin) passkeyOwner(ctx context.Context, r Repo, ip string, handle, credID []byte) (PasskeyUser, *Account, error) {
	pk, err := r.GetPasskey(ctx, credID)
	if kernel.Is(err, kernel.KindNotFound) {
		return PasskeyUser{}, nil, kernel.Unauthorized("this passkey is not known here").WithFix("sign in another way, then add this passkey in Settings")
	}
	if err != nil {
		return PasskeyUser{}, nil, err
	}
	if len(handle) > 0 && !bytes.Equal(handle, []byte(pk.Account)) {
		return PasskeyUser{}, nil, kernel.Unauthorized("this passkey belongs to another account")
	}
	acct, err := r.Account(ctx, pk.Account)
	if err != nil {
		return PasskeyUser{}, nil, err
	}
	if wait := s.addressSlowed(acct.ID, ip); wait > 0 {
		return PasskeyUser{}, nil, errSlowDown(wait)
	}
	u, err := passkeyUser(ctx, r, acct)
	return u, acct, err
}

func passkeyUser(ctx context.Context, r Repo, acct *Account) (PasskeyUser, error) {
	pks, err := r.ListPasskeys(ctx, acct.ID)
	name := acct.Email
	if name == "" {
		name = acct.Name
	}
	if name == "" {
		name = string(acct.Role)
	}
	return PasskeyUser{Account: acct.ID, Handle: []byte(acct.ID), Name: name, Credentials: pks}, err
}

// AddPasskeyStart begins adding a passkey to the signed-in account.
func (s *Signin) AddPasskeyStart(ctx context.Context, p *accessdomain.Principal, name string) (CeremonyOutput, error) {
	if s.d.Passkeys == nil {
		return CeremonyOutput{}, errNoPasskeys()
	}
	acct, err := s.account(ctx, p.Owner)
	if err != nil {
		return CeremonyOutput{}, err
	}
	u, err := passkeyUser(ctx, s.d.Store, acct)
	if err != nil {
		return CeremonyOutput{}, err
	}
	opts, state, err := s.d.Passkeys.BeginRegistration(u)
	if err != nil {
		return CeremonyOutput{}, err
	}
	id, err := s.newStep(ctx, StepPasskeyAdd, p.Owner, "", passkeyAdd{State: state, Name: clipName(name)}, stepLifetimeShort)
	return CeremonyOutput{CeremonyID: id, Options: opts}, err
}

// AddPasskeyFinish stores the new passkey. The first one comes with
// recovery codes.
func (s *Signin) AddPasskeyFinish(ctx context.Context, p *accessdomain.Principal, in CeremonyInput) (PasskeyAdded, error) {
	if s.d.Passkeys == nil {
		return PasskeyAdded{}, errNoPasskeys()
	}
	var add passkeyAdd
	st, err := s.takeStep(ctx, s.d.Store, StepPasskeyAdd, in.CeremonyID, "", &add)
	if err != nil {
		return PasskeyAdded{}, err
	}
	if st.Account != p.Owner {
		return PasskeyAdded{}, kernel.Forbidden("this passkey was started by another account")
	}
	acct, err := s.account(ctx, p.Owner)
	if err != nil {
		return PasskeyAdded{}, err
	}
	u, err := passkeyUser(ctx, s.d.Store, acct)
	if err != nil {
		return PasskeyAdded{}, err
	}
	pk, err := s.d.Passkeys.FinishRegistration(u, add.State, in.Response)
	if err != nil {
		return PasskeyAdded{}, err
	}
	return s.storePasskey(ctx, p, pk, add.Name, len(u.Credentials) == 0)
}

func (s *Signin) storePasskey(ctx context.Context, p *accessdomain.Principal, pk *Passkey, name string, first bool) (PasskeyAdded, error) {
	now := s.d.Clock.Now()
	pk.Account, pk.Name, pk.CreatedAt, pk.LastUsedAt = p.Owner, name, now, now
	if pk.Name == "" {
		pk.Name = "Passkey"
	}
	out := PasskeyAdded{Passkey: passkeyView(*pk)}
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		if err := r.CreatePasskey(ctx, pk); err != nil {
			return err
		}
		if first {
			codes, err := s.replaceCodes(ctx, r, p.Owner)
			if err != nil {
				return err
			}
			out.RecoveryCodes = codes
		}
		return s.log(ctx, r, p.Owner, LogPasskeyAdded, nil, pk.Name)
	})
	return out, err
}

// Passkeys lists the account's passkeys.
func (s *Signin) Passkeys(ctx context.Context, account kernel.OwnerID) (PasskeyList, error) {
	own, err := s.d.Store.PasskeySettings(ctx, account)
	if err != nil {
		return PasskeyList{}, err
	}
	out := PasskeyList{OldRecoveryCodes: own.OldCodes, Passkeys: make([]PasskeyView, 0, len(own.Passkeys))}
	for _, pk := range own.Passkeys {
		out.Passkeys = append(out.Passkeys, passkeyView(pk))
	}
	st, err := readSettings(own.Server)
	if err != nil || !st.SSO.On || s.d.SSO == nil {
		return out, err
	}
	issuers, err := s.d.Store.SSOIssuers(ctx, account)
	out.SSO = &CompanyAccount{Name: st.SSO.Name, Connected: st.SSO.connected(issuers)}
	return out, err
}

// RemovePasskey deletes one of the account's passkeys, but not the one that is
// the owner's last working way to sign in.
func (s *Signin) RemovePasskey(ctx context.Context, account kernel.OwnerID, id string) error {
	raw, err := base64.RawURLEncoding.DecodeString(id)
	if err != nil {
		return kernel.NotFound("no passkey %s", id)
	}
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	return s.d.Store.InTx(ctx, func(r Repo) error {
		ok, err := r.DeletePasskey(ctx, account, raw)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.NotFound("no passkey %s", id)
		}
		if err := s.checkPasskeyGone(ctx, r, account); err != nil {
			return err
		}
		return s.log(ctx, r, account, LogPasskeyRemoved, nil, "")
	})
}

func passkeyView(pk Passkey) PasskeyView {
	return PasskeyView{ID: base64.RawURLEncoding.EncodeToString(pk.ID), Name: pk.Name, CreatedAt: kernel.Millis(pk.CreatedAt),
		LastUsedAt: kernel.Millis(pk.LastUsedAt), Synced: pk.BackupState, Legacy: !pk.RequireVerification}
}
