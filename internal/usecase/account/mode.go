package account

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// settingMode is the settings key that holds the mode.
const settingMode = "server_mode"

// ValidMode reports whether m names a mode.
func ValidMode(m string) bool { return m == spec.ModeLocal || m == spec.ModePublic }

// Mode is the server's mode now: CADENZA_MODE if set, else the setting.
func (s *Service) Mode() string {
	if ValidMode(s.d.Config.ModeEnv) {
		return s.d.Config.ModeEnv
	}
	return s.mode.Load().(string)
}

// Public reports whether the server runs in Public mode.
func (s *Service) Public() bool { return s.Mode() == spec.ModePublic }

func (s *Service) storedMode(ctx context.Context) (string, error) {
	v, err := s.d.Settings.GetSetting(ctx, settingMode)
	if kernel.Is(err, kernel.KindNotFound) || (err == nil && !ValidMode(v)) {
		return spec.ModeLocal, nil
	}
	return v, err
}

// ServerMode describes the mode for Settings → Server mode.
func (s *Service) ServerMode() spec.ServerMode {
	return spec.ServerMode{Mode: s.Mode(), Locked: ValidMode(s.d.Config.ModeEnv), PublicURL: s.d.Config.PublicURL,
		Email: s.d.Mailer != nil && s.d.Mailer.Enabled()}
}

// SetMode switches the mode. CADENZA_MODE, when set, wins (R35). Local is one
// person's space (R68), so a server with other accounts stays Public.
func (s *Service) SetMode(ctx context.Context, actor kernel.OwnerID, mode string) (spec.ServerMode, error) {
	if !ValidMode(mode) {
		return spec.ServerMode{}, kernel.Invalid("the mode is local or public, not %q", mode)
	}
	if ValidMode(s.d.Config.ModeEnv) {
		return spec.ServerMode{}, kernel.Conflict("CADENZA_MODE sets the mode to %s", s.d.Config.ModeEnv).
			WithFix("change CADENZA_MODE in the server's environment and restart it")
	}
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		if mode == spec.ModeLocal {
			n, err := r.CountAccounts(ctx)
			if err != nil {
				return err
			}
			if n > 1 {
				return kernel.Conflict("Local mode is one person's space, and this server has %d accounts", n).
					WithFix("keep Public, or move the other accounts to another server with Export and Import")
			}
		}
		return s.log(ctx, r, actor, "mode", "", mode)
	})
	if err != nil {
		return spec.ServerMode{}, err
	}
	if err := s.d.Settings.SetSetting(ctx, settingMode, mode); err != nil {
		return spec.ServerMode{}, err
	}
	s.mode.Store(mode)
	return s.ServerMode(), nil
}
