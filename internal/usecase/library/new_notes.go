package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// startsOnlyYou reports whether a note whose app doesn't say how it starts is
// for the owner only. A setting that can't be read keeps it private: the
// owner can open it up later, and nobody can take back what an agent read.
func (s *Service) startsOnlyYou(ctx context.Context, owner kernel.OwnerID) bool {
	if s.newNotes == nil {
		return false
	}
	follow, err := s.newNotes.NewNotesFollowLevel(ctx, owner)
	return err != nil || !follow
}

// asNewNote gives a drawing or a filled page whose app names no audience the
// one new notes start with. Apps from before 0.3.16 name none.
func (s *Service) asNewNote(ctx context.Context, owner kernel.OwnerID, up UploadArtifactInput) UploadArtifactInput {
	if up.Rule != "" || up.Hidden {
		return up
	}
	up.unsaid = true
	if s.startsOnlyYou(ctx, owner) {
		up.Rule, up.Hidden = permissiondomain.RuleOwnerOnly, true
	}
	return up
}
