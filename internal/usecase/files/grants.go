// Upload grants: each upload the server signs has one, which says who may
// record the file it brings.

package files

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Reuploaded reports whether bytes the owner already has were just uploaded
// again through a grant of this session, and then notes the session as one of
// the file's uploaders. Another session's stored file looks new to an agent,
// so its CLI uploads the bytes again: having them is what lets it post the
// file, where knowing the hash alone never does. An upload another session
// overwrote no longer shows, so the agent's CLI makes it once more.
func (s *Service) Reuploaded(ctx context.Context, owner kernel.OwnerID, sessionID string, ref media.FileRef) (bool, error) {
	grants, err := s.repo.UploadGrants(ctx, owner, ref.SHA256, s.clock.Now().Add(-UploadGrantTTL))
	if err != nil {
		return false, err
	}
	grants = ownGrants(grants, sessionID)
	if len(grants) == 0 {
		return false, nil
	}
	defer s.dropper.Lock(ref.SHA256)()
	grant, matched, err := s.uploadMatchesGrant(ctx, ref, grants, sessionID)
	if err != nil || !matched {
		return false, err
	}
	if err := s.dropSpare(ctx, grant); err != nil {
		return false, err
	}
	if err := s.repo.RecordUpload(ctx, owner, ref.SHA256, sessionID, s.clock.Now()); err != nil {
		return false, err
	}
	return true, s.repo.ConsumeUploadGrant(ctx, owner, ref.SHA256, grant.UploadID)
}

// ownGrants are the grants handed to the session ("" for the owner).
func ownGrants(grants []Grant, sessionID string) []Grant {
	var out []Grant
	for _, g := range grants {
		if g.SessionID == sessionID {
			out = append(out, g)
		}
	}
	return out
}

// firstUseGrants are the live grants that may bring a file the owner has no
// record of: for an agent those of its own session, for the owner every one.
func (s *Service) firstUseGrants(ctx context.Context, owner kernel.OwnerID, sessionID, sha256 string) ([]Grant, error) {
	grants, err := s.repo.UploadGrants(ctx, owner, sha256, s.clock.Now().Add(-UploadGrantTTL))
	if err != nil || sessionID == "" {
		return grants, err
	}
	return ownGrants(grants, sessionID), nil
}

// grantUpload signs an upload of ref and notes it for owner, so confirming
// the file later records it as the owner's.
func (s *Service) grantUpload(ctx context.Context, owner kernel.OwnerID, sessionID string, ref media.FileRef, ttl time.Duration) (Upload, error) {
	defer s.dropper.grants.lock(ref.SHA256)()
	uploadID := kernel.NewID(UploadIDPrefix)
	up, err := s.presignPut(ctx, uploadID, ref, ttl)
	if err != nil {
		return Upload{}, kernel.Unavailable("file storage is not reachable").WithFix("check the server's storage settings")
	}
	now := s.clock.Now()
	return up, s.repo.GrantUpload(ctx, owner, ref.SHA256, Grant{Size: ref.Size, UploadID: uploadID, SessionID: sessionID}, now, now.Add(-UploadAccountingTime))
}

// endGrant uses up the grant a confirm went by. Another session's stays: that
// session still has to show it holds the bytes (Reuploaded).
func (s *Service) endGrant(ctx context.Context, owner kernel.OwnerID, sessionID string, ref media.FileRef, grant Grant) error {
	return endGrantIn(ctx, s.repo, owner, sessionID, ref, grant)
}

func endGrantIn(ctx context.Context, r Recorder, owner kernel.OwnerID, sessionID string, ref media.FileRef, grant Grant) error {
	if grant.SessionID != "" && grant.SessionID != sessionID {
		return nil
	}
	return r.ConsumeUploadGrant(ctx, owner, ref.SHA256, grant.UploadID)
}
