package app

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// announceSetup prints the first-run setup token in the log while the server
// has no owner: whoever sets it up from another computer must be able to
// read the log, so the first caller on the network can't claim it. A server
// with an owner address (CADENZA_OWNER_EMAIL) makes no token: that address
// becomes the owner when it first signs in (Public mode), or its emailed
// link sets the server up (Local mode).
func (s *Server) announceSetup(svc *access.Service, sg *access.Signin) {
	ctx := context.Background()
	has, err := svc.HasOwner(ctx)
	if err != nil {
		return
	}
	if has {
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
	s.log.Warn("this server is not set up yet: open it on this computer, or enter this setup token when asked",
		"setup_token", s.setupToken)
}
