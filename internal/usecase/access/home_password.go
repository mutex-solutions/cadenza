package access

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func (s *Signin) homePassword(st Settings) bool {
	if s.d.HomePasswordBlocked {
		return false
	}
	if s.d.HomePassword != nil {
		return *s.d.HomePassword
	}
	return st.HomePassword
}

func (s *Signin) passwordSource(c Client, st Settings) bool {
	if !s.localMode() {
		return true
	}
	if s.homePassword(st) {
		return c.Home
	}
	return c.Loopback
}

// SetHomePassword is separate from replacing sign-in settings: an old
// client can't reset it, and a session alone can't open password sign-in.
func (s *Signin) SetHomePassword(ctx context.Context, p *accessdomain.Principal, c Client, on bool, password string) (SigninSettings, error) {
	if !s.localMode() || !c.Home || p.Role != accessdomain.RoleOwner {
		return SigninSettings{}, kernel.Forbidden("only the owner on the home network can change this setting").WithFix("use the owner account on a direct connection to the home network")
	}
	if s.d.HomePassword != nil || s.d.HomePasswordBlocked {
		return SigninSettings{}, kernel.Forbidden("the server configuration locks home network sign-in").WithFix("check the server addresses and CADENZA_HOME_PASSWORD")
	}
	o, err := s.d.Store.GetOwner(ctx)
	if err != nil {
		return SigninSettings{}, err
	}
	if o.ID != p.Owner || o.PasswordHash == "" {
		return SigninSettings{}, kernel.Forbidden("this requires the owner's password").WithFix("connect by approval code instead")
	}
	acct, err := s.passwordAttempt(ctx, c, o.ID)
	if err != nil {
		return SigninSettings{}, err
	}
	wrong := kernel.Invalid("wrong password").WithFix("enter the current owner password")
	if err := s.checkPassword(ctx, c, acct, password, o.PasswordHash, wrong); err != nil {
		return SigninSettings{}, err
	}
	return s.saveSettings(ctx, p, func(r Repo, cur Settings) (Settings, error) {
		current, err := r.GetOwner(ctx)
		if err != nil {
			return cur, err
		}
		if current.ID != o.ID || current.PasswordHash != o.PasswordHash || !s.localMode() {
			return cur, kernel.Conflict("the password or server mode changed").WithFix("reload Settings and try again")
		}
		cur.HomePassword = on
		return cur, nil
	})
}
