package access

import (
	"bytes"
	"context"
	"encoding/base64"
	"strings"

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
// The ceremony is used up whether or not the answer is right.
func (s *Signin) PasskeyLoginFinish(ctx context.Context, c Client, in CeremonyInput) (Grant, error) {
	if s.d.Passkeys == nil {
		return Grant{}, errNoPasskeys()
	}
	var state []byte
	if _, err := s.takeStep(ctx, s.d.Store, StepPasskeyLogin, in.CeremonyID, "", &state); err != nil {
		return Grant{}, err
	}
	var acct *Account
	used, err := s.d.Passkeys.FinishLogin(state, in.Response, func(handle, credID []byte) (PasskeyUser, error) {
		u, a, err := s.passkeyOwner(ctx, c.IP, handle, credID)
		acct = a
		return u, err
	})
	if err != nil {
		if acct != nil {
			return Grant{}, s.fail(ctx, acct, c, MethodPasskey, err)
		}
		return Grant{}, err
	}
	if err := s.allowed(ctx, acct, MethodPasskey); err != nil {
		return Grant{}, err
	}
	used.LastUsedAt = s.d.Clock.Now()
	if err := s.d.Store.UsePasskey(ctx, used); err != nil {
		return Grant{}, err
	}
	return s.open(ctx, c, acct, MethodPasskey)
}

// passkeyOwner finds the account a passkey belongs to, checking that the
// browser's user handle names the same account.
func (s *Signin) passkeyOwner(ctx context.Context, ip string, handle, credID []byte) (PasskeyUser, *Account, error) {
	pk, err := s.d.Store.GetPasskey(ctx, credID)
	if kernel.Is(err, kernel.KindNotFound) {
		return PasskeyUser{}, nil, kernel.Unauthorized("this passkey is not known here").WithFix("sign in another way, then add this passkey in Settings")
	}
	if err != nil {
		return PasskeyUser{}, nil, err
	}
	if len(handle) > 0 && !bytes.Equal(handle, []byte(pk.Account)) {
		return PasskeyUser{}, nil, kernel.Unauthorized("this passkey belongs to another account")
	}
	acct, err := s.account(ctx, pk.Account)
	if err != nil {
		return PasskeyUser{}, nil, err
	}
	if wait := s.addressSlowed(acct.ID, ip); wait > 0 {
		return PasskeyUser{}, nil, errSlowDown(wait)
	}
	u, err := s.passkeyUser(ctx, acct)
	return u, acct, err
}

// passkeyUser is an account with its passkeys, as WebAuthn sees it.
func (s *Signin) passkeyUser(ctx context.Context, acct *Account) (PasskeyUser, error) {
	pks, err := s.d.Store.ListPasskeys(ctx, acct.ID)
	name := acct.Email
	if name == "" {
		name = acct.Name
	}
	if name == "" {
		name = string(acct.Role)
	}
	return PasskeyUser{Account: acct.ID, Handle: []byte(acct.ID), Name: name, Credentials: pks}, err
}

// allowed checks the server lets this account sign in this way, and drops an
// admin role the provider gave: only an SSO sign-in can confirm it again (T7).
func (s *Signin) allowed(ctx context.Context, acct *Account, method string) error {
	st, err := s.settings(ctx, s.d.Store)
	if err != nil {
		return err
	}
	if !st.Allows(method, acct.Role) {
		return kernel.Forbidden("this server does not allow signing in this way").WithFix("use the sign-in your admin set up")
	}
	return s.dropProviderRole(ctx, acct)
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
	u, err := s.passkeyUser(ctx, acct)
	if err != nil {
		return CeremonyOutput{}, err
	}
	opts, state, err := s.d.Passkeys.BeginRegistration(u)
	if err != nil {
		return CeremonyOutput{}, err
	}
	id, err := s.newStep(ctx, StepPasskeyAdd, p.Owner, "", passkeyAdd{State: state, Name: clip(strings.TrimSpace(name), 64)}, stepLifetimeShort)
	return CeremonyOutput{CeremonyID: id, Options: opts}, err
}

// AddPasskeyFinish stores the new passkey. The first one comes with
// recovery codes (R55).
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
	u, err := s.passkeyUser(ctx, acct)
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
	pks, err := s.d.Store.ListPasskeys(ctx, account)
	out := PasskeyList{Passkeys: make([]PasskeyView, 0, len(pks))}
	for _, pk := range pks {
		out.Passkeys = append(out.Passkeys, passkeyView(pk))
	}
	return out, err
}

// RemovePasskey deletes one of the account's passkeys.
func (s *Signin) RemovePasskey(ctx context.Context, account kernel.OwnerID, id string) error {
	raw, err := base64.RawURLEncoding.DecodeString(id)
	if err != nil {
		return kernel.NotFound("no passkey %s", id)
	}
	return s.d.Store.InTx(ctx, func(r Repo) error {
		ok, err := r.DeletePasskey(ctx, account, raw)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.NotFound("no passkey %s", id)
		}
		return s.log(ctx, r, account, LogPasskeyRemoved, nil, "")
	})
}

func passkeyView(pk Passkey) PasskeyView {
	return PasskeyView{ID: base64.RawURLEncoding.EncodeToString(pk.ID), Name: pk.Name, CreatedAt: kernel.Millis(pk.CreatedAt),
		LastUsedAt: kernel.Millis(pk.LastUsedAt), Synced: pk.BackupState}
}
