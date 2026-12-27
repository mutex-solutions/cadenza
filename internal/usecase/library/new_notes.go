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
// one new notes start with. Apps from before 0.3.16 name none, or the phone's
// only the rule "owner": that is Only you, which agents don't see at all.
func (s *Service) asNewNote(ctx context.Context, owner kernel.OwnerID, up UploadArtifactInput) UploadArtifactInput {
	if up.Rule != "" || up.Hidden {
		up.Hidden = up.Hidden || up.ruleOnly && up.Rule == permissiondomain.RuleOwnerOnly
		return up
	}
	up.unsaid = true
	if s.startsOnlyYou(ctx, owner) {
		up.Rule, up.Hidden = permissiondomain.RuleOwnerOnly, true
	}
	return up
}

// startAsNewNote gives a new note about to be published the audience new notes
// start with when its app, from before live drafts, can't say.
func (s *Service) startAsNewNote(ctx context.Context, d *Draft) {
	if d.ArtifactID != "" || d.Live || d.OnlyOwner {
		return
	}
	d.OnlyOwner, d.unsaid = s.startsOnlyYou(ctx, d.Owner), true
}
