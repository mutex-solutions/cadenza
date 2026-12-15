package app

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
)

// FileShare exports and opens .cadenza files, for the console commands.
func (s *Server) FileShare() *fileshare.Service { return s.fileShare }

// OwnerID is the server's owner, for console commands acting as them. It is
// NotFound before first-run setup.
func (s *Server) OwnerID(ctx context.Context) (kernel.OwnerID, error) {
	o, err := s.store.Access().GetOwner(ctx)
	if err != nil {
		return "", err
	}
	return o.ID, nil
}
