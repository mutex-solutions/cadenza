package files

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"io"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// ReadConfirmed is only for refs inside ConfirmWith or ConfirmFor: until
// their transaction commits, Open cannot see the file's record.
func (s *Service) ReadConfirmed(ctx context.Context, ref media.FileRef, limit int64) ([]byte, error) {
	if ref.Size > limit {
		return nil, kernel.Invalid("%s %s", cmp.Or(ref.Name, "the drawing"), media.Over(ref.Size, limit))
	}
	r, err := s.blobs.ReadBlob(ctx, ref.SHA256)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit || fmt.Sprintf("%x", sha256.Sum256(b)) != ref.SHA256 {
		return nil, kernel.Invalid("wrong drawing file")
	}
	return b, nil
}

// WriteGenerated records server-made bytes with the version that uses them.
func (s *Service) WriteGenerated(ctx context.Context, owner kernel.OwnerID, ref media.FileRef, b []byte, store func(RecordFiles) error) error {
	if ref.Size != int64(len(b)) || ref.SHA256 != fmt.Sprintf("%x", sha256.Sum256(b)) {
		return kernel.Invalid("wrong file hash")
	}
	defer s.dropper.Lock(ref.SHA256)()
	found, ok, err := s.storedRecord(ctx, owner, ref)
	if err != nil {
		return err
	}
	if found && ok {
		return store(func(context.Context, Recorder) error { return nil })
	}
	if s.quota != nil {
		defer s.quotaLocks.lockAll([]string{string(owner)})()
		if err = s.quota.AllowBytes(ctx, owner, ref.Size); err != nil {
			return err
		}
	}
	w, ok := s.blobs.(interface {
		WriteBlob(context.Context, string, int64, io.Reader) error
	})
	if !ok {
		return kernel.Unavailable("cannot store drawing")
	}
	if _, exists, err := s.blobs.Stat(ctx, ref.SHA256); err != nil {
		return err
	} else if !exists {
		if err = w.WriteBlob(ctx, ref.SHA256, ref.Size, bytes.NewReader(b)); err != nil {
			return err
		}
	} else if _, err = s.ReadConfirmed(ctx, ref, ref.Size); err != nil {
		return err
	}
	return store(func(ctx context.Context, r Recorder) error { return r.SaveFile(ctx, s.newRecord(owner, ref, ref.Size)) })
}

// StoredSize supplies the size for a file known only by hash in a drawing.
func (s *Service) StoredSize(ctx context.Context, owner kernel.OwnerID, hash string) (int64, error) {
	r, err := s.repo.GetFile(ctx, owner, hash)
	if err != nil {
		return 0, err
	}
	return r.Size, nil
}

// ReadAgentUpload checks the grant on bytes not yet recorded. For known files
// the caller must already have checked the agent's right to use the file.
func (s *Service) ReadAgentUpload(ctx context.Context, owner kernel.OwnerID, session string, ref media.FileRef, limit int64) ([]byte, error) {
	defer s.dropper.Lock(ref.SHA256)()
	found, ok, err := s.storedRecord(ctx, owner, ref)
	if err != nil {
		return nil, err
	}
	if !found {
		grants, err := s.repo.UploadGrants(ctx, owner, ref.SHA256, s.clock.Now().Add(-UploadGrantTTL))
		if err != nil {
			return nil, err
		}
		grants = ownGrants(grants, session)
		if len(grants) > 0 {
			_, ok, err = s.uploadMatchesGrant(ctx, ref, grants, session)
			if err != nil {
				return nil, err
			}
		}
	}
	if !ok {
		return nil, NotUploaded(ref)
	}
	return s.ReadConfirmed(ctx, ref, limit)
}
