package access

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// OwnerPasskeysRemoved is what RemoveOwnerPasskeys did, and how the owner
// signs in now: with the password alone, or else with a code sent to Email.
type OwnerPasskeysRemoved struct {
	Removed  int
	Password bool
	Email    string
	// EmailCodeTurnedOn is true when email codes were off and are now on.
	EmailCodeTurnedOn bool
	// SignedOut is true when the owner was signed in somewhere; now nowhere.
	SignedOut bool
	// BehindSSO is true with company sign-in only: the sign-in page keeps
	// the owner's own ways in behind Owner sign-in.
	BehindSSO bool
	// CanAddPasskey is true when this server offers passkeys.
	CanAddPasskey bool
}

// onCommandLine is where the security log says these changes were made.
const onCommandLine = "on the server's command line"

// RemoveOwnerPasskeys removes every passkey of the owner, who lost them, and
// signs the owner out everywhere: whoever has the passkey may be signed in
// too. Devices approved on a Local server and agents stay. It is only reachable from the server's own command line. It never leaves the
// owner without a way in: a password that works alone, or else an email code,
// which it turns on for the server if it must; with neither it removes nothing.
func (s *Signin) RemoveOwnerPasskeys(ctx context.Context) (OwnerPasskeysRemoved, error) {
	var out OwnerPasskeysRemoved
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		o, err := lockedOwner(ctx, r)
		if err != nil {
			return err
		}
		st, err := s.settings(ctx, r)
		if err != nil {
			return err
		}
		out.BehindSSO, out.CanAddPasskey = st.SSO.On && st.SSO.Only, st.Methods(s.mailReady()).Passkey
		out.Password = o.PasswordHash != "" && !o.EmailSetup
		if !out.Password {
			if err := s.ownerEmailCode(ctx, r, o.ID, st, &out); err != nil {
				return err
			}
		}
		pks, err := r.ListPasskeys(ctx, o.ID)
		if err != nil {
			return err
		}
		for _, pk := range pks {
			if _, err := r.DeletePasskey(ctx, o.ID, pk.ID); err != nil {
				return err
			}
			if err := s.log(ctx, r, o.ID, LogPasskeyRemoved, nil, onCommandLine); err != nil {
				return err
			}
		}
		out.Removed = len(pks)
		now := s.d.Clock.Now()
		if err := endStartedSignins(ctx, r, o.ID, now); err != nil {
			return err
		}
		n, err := r.EndOtherSigninDevices(ctx, o.ID, "", now)
		if err != nil || n == 0 {
			return err
		}
		out.SignedOut = true
		return s.log(ctx, r, o.ID, LogDeviceEnded, nil, onCommandLine)
	})
	if err != nil {
		return OwnerPasskeysRemoved{}, err
	}
	return out, nil
}

// lockedOwner is the server's owner, with the lock that every end of a sign-in
// takes first.
func lockedOwner(ctx context.Context, r Repo) (*accessdomain.Owner, error) {
	o, err := r.GetOwner(ctx)
	if err != nil {
		return nil, err
	}
	return o, r.LockOwner(ctx, o.ID)
}

// ownerEmailCode makes sure an emailed code can sign the owner in.
func (s *Signin) ownerEmailCode(ctx context.Context, r Repo, owner kernel.OwnerID, st Settings, out *OwnerPasskeysRemoved) error {
	acct, err := r.Account(ctx, owner)
	if err != nil {
		return err
	}
	if acct.Email == "" || !s.mailReady() {
		return kernel.Conflict("without a passkey the owner could not sign in: this owner needs a code by email, and this server can't send one").
			WithFix("set CADENZA_SMTP_URL and CADENZA_SMTP_FROM, then run this again; no passkey was removed")
	}
	out.Email = acct.Email
	if st.Allows(MethodEmail, AccountOwner) {
		return nil
	}
	st.EmailLink, out.EmailCodeTurnedOn = true, true
	raw, err := jsonBytes(st)
	if err != nil {
		return err
	}
	if err := r.SaveSigninSettings(ctx, raw, s.d.Clock.Now()); err != nil {
		return err
	}
	return s.log(ctx, r, owner, LogSettingsChanged, nil, "email code on, "+onCommandLine)
}
