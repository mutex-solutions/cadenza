package account

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const settingMode = "server_mode"

// ValidMode reports whether m names a mode.
func ValidMode(m string) bool { return m == ModeLocal || m == ModePublic }

// Mode is the server's mode now. Precedence: CADENZA_MODE wins (and is
// locked), then the stored server_mode setting, then the startup default.
func (s *Service) Mode() string {
	if ValidMode(s.d.Config.ModeEnv) {
		return s.d.Config.ModeEnv
	}
	return s.mode.Load().(string)
}

// Public reports whether the server runs in Public mode.
func (s *Service) Public() bool { return s.Mode() == ModePublic }

// defaultMode is the mode before any setting is stored: the startup mode
// resolved from the environment and addresses, or Local if none was given.
func (s *Service) defaultMode() string {
	if ValidMode(s.d.Config.DefaultMode) {
		return s.d.Config.DefaultMode
	}
	return ModeLocal
}

func (s *Service) storedMode(ctx context.Context) (string, error) {
	v, err := s.d.Settings.GetSetting(ctx, settingMode)
	if kernel.Is(err, kernel.KindNotFound) || (err == nil && !ValidMode(v)) {
		return s.defaultMode(), nil
	}
	return v, err
}

// ServerMode describes the mode for Settings → Server admin → Server.
func (s *Service) ServerMode() ServerMode {
	return ServerMode{Mode: s.Mode(), Locked: ValidMode(s.d.Config.ModeEnv), PublicURL: s.d.Config.PublicURL,
		Email: s.d.Mailer != nil && s.d.Mailer.Enabled(), OpenSignup: s.d.Config.OpenSignup}
}

// HoldMode keeps the mode stable while an account may be created. Take it
// before opening the transaction and release it only after commit.
func (s *Service) HoldMode() (release func(), err error) {
	if !s.modeMu.TryRLock() {
		return nil, kernel.Conflict("the server is changing mode").WithFix("try again in a moment")
	}
	return s.modeMu.RUnlock, nil
}

// SetMode switches the mode. CADENZA_MODE, when set, wins. Local is one
// person's space, so a server with other accounts stays Public.
func (s *Service) SetMode(ctx context.Context, actor kernel.OwnerID, mode string) (ServerMode, error) {
	if !ValidMode(mode) {
		return ServerMode{}, kernel.Invalid("the mode is local or public, not %q", mode)
	}
	if ValidMode(s.d.Config.ModeEnv) {
		return ServerMode{}, kernel.Conflict("CADENZA_MODE sets the mode to %s", s.d.Config.ModeEnv).
			WithFix("change CADENZA_MODE in the server's environment and restart it")
	}
	if mode == ModeLocal && s.d.Config.PublicAddress != "" {
		return ServerMode{}, kernel.Invalid("Local mode refuses a public address, but %s is public", s.d.Config.PublicAddress).
			WithFix("use a private CADENZA_PUBLIC_URL, CADENZA_WEB_URL and CADENZA_ADDR, or keep Public mode")
	}
	s.modeMu.Lock()
	defer s.modeMu.Unlock()
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		if _, err := actingAdmin(ctx, r, actor); err != nil {
			return err
		}
		if mode == ModeLocal {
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
		return ServerMode{}, err
	}
	if err := s.d.Settings.SetSetting(ctx, settingMode, mode); err != nil {
		return ServerMode{}, err
	}
	s.mode.Store(mode)
	return s.ServerMode(), nil
}
