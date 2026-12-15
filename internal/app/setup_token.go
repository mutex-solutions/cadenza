package app

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// announceSetup prints the first-run setup token in the log while the server
// has no owner: whoever sets it up from another computer must be able to
// read the log, so the first caller on the network can't claim it.
func (s *Server) announceSetup(svc *access.Service) {
	has, err := svc.HasOwner(context.Background())
	if err != nil || has {
		return
	}
	s.log.Warn("this server is not set up yet: open it on this computer, or enter this setup token when asked",
		"setup_token", svc.NewSetupToken())
}
