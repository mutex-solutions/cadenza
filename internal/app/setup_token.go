package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// SetupTokenFile keeps the first-run token in the data folder, readable only
// by the server's account, so `cadenza-server address` (and the installer,
// which runs it) can show it to whoever installed a server running as a
// service. It is removed once the server has an owner.
const SetupTokenFile = "setup-token"

// ReadSetupToken is the token a server waiting for setup saved in dataDir,
// or "".
func ReadSetupToken(dataDir string) string {
	b, err := os.ReadFile(filepath.Join(dataDir, SetupTokenFile))
	if err != nil {
		return ""
	}
	t := strings.TrimSpace(string(b))
	if !strings.HasPrefix(t, access.PrefixSetup) {
		return ""
	}
	return t
}

// announceSetup prepares the first-run setup token while the server
// has no owner: whoever sets it up from another computer, or sets up a
// Public server, must be able to read the log, so the first caller on the
// network can't claim it. A server with an owner address
// (CADENZA_OWNER_EMAIL) makes no token: that address becomes the owner when
// it first signs in (Public mode), or its emailed link sets the server up
// (Local mode).
func (s *Server) announceSetup(svc *access.Service, sg *access.Signin) {
	ctx := context.Background()
	has, err := svc.HasOwner(ctx)
	if err != nil {
		return
	}
	if has {
		_ = os.Remove(filepath.Join(s.cfg.DataDir, SetupTokenFile))
		if other, err := sg.OwnerEmailDiffers(ctx); err == nil && other != "" {
			s.log.Info("CADENZA_OWNER_EMAIL has no effect: this server already has an owner with another address",
				"owner_email", other, "configured", s.cfg.Accounts.OwnerEmail)
		}
		return
	}
	if sg.ClaimByEmail() {
		s.log.Info("this server has no owner yet: the owner address becomes the owner when it first signs in (no setup token)",
			"owner_email", s.cfg.Accounts.OwnerEmail)
		return
	}
	if sg.SetupByEmail() {
		s.log.Warn("this server is not set up yet: waiting for the owner address to finish setup from the emailed link (no setup token)",
			"owner_email", s.cfg.Accounts.OwnerEmail)
		return
	}
	s.setupToken = svc.NewSetupToken()
}

// saveSetupToken logs the serving server's token and saves it for `cadenza-server
// address`. Only Run calls it: the server's other commands build a Server
// too, with a token the running server doesn't know.
func (s *Server) saveSetupToken() {
	if s.setupToken == "" {
		return
	}
	// A Public server always asks for the token. A browser in front of a
	// container's published port is never on the server's own computer, so
	// there the token is the only way too.
	msg := "this server is not set up yet: open it on this computer, or enter this setup token when asked"
	if !s.cfg.Local() || !s.cfg.ownInterfaces() {
		msg = "this server is not set up yet: enter this setup token when asked"
	}
	s.log.Warn(msg, "setup_token", s.setupToken)
	if err := os.WriteFile(filepath.Join(s.cfg.DataDir, SetupTokenFile), []byte(s.setupToken+"\n"), 0o600); err != nil {
		s.log.Warn("could not save the setup token for cadenza-server address", "err", err)
	}
}
