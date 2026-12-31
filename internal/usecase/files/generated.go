package files

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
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
	if err := s.dropper.Settled(ctx, ref.SHA256); err != nil {
		return err
	}
	if s.quota != nil {
		defer s.quotaLocks.lockAll([]string{string(owner)})()
		if err = s.quota.AllowBytes(ctx, owner, ref.Size); err != nil {
			return err
		}
	}
	created, err := s.writeGenerated(ctx, ref, b)
	if err != nil {
		return err
	}
	err = store(func(ctx context.Context, r Recorder) error { return r.SaveFile(ctx, s.newRecord(owner, ref, ref.Size)) })
	if err != nil && created {
		if cleanup := s.dropper.dropUnheld(context.WithoutCancel(ctx), ref.SHA256, true); cleanup != nil {
			return errors.Join(err, cleanup)
		}
	}
	return err
}

func (s *Service) writeGenerated(ctx context.Context, ref media.FileRef, b []byte) (created bool, err error) {
	_, exists, err := s.blobs.Stat(ctx, ref.SHA256)
	if err != nil {
		return false, err
	}
	if exists {
		_, err = s.ReadConfirmed(ctx, ref, ref.Size)
		return false, err
	}

	w, ok := s.blobs.(interface {
		WriteBlob(context.Context, string, int64, io.Reader) error
	})
	if !ok {
		return false, kernel.Unavailable("cannot store drawing")
	}
	src := &MissingBlob{Reader: bytes.NewReader(b)}
	err = w.WriteBlob(ctx, ref.SHA256, ref.Size, src)
	return !src.Reused && err == nil, err
}

// ReadAgentUpload checks the grant on bytes not yet recorded. For known files
// the caller must already have checked the agent's right to use the file. With
// fresh the caller has just found no record of it, so the grant is read first,
// and a record only when no grant brought the bytes.
func (s *Service) ReadAgentUpload(ctx context.Context, owner kernel.OwnerID, session string, ref media.FileRef, fresh bool, limit int64) ([]byte, error) {
	defer s.dropper.Lock(ref.SHA256)()
	var found, ok bool
	var err error
	if !fresh {
		if found, ok, err = s.storedRecord(ctx, owner, ref); err != nil {
			return nil, err
		}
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
	if fresh && !ok {
		// Another call may have recorded the file since.
		if _, ok, err = s.storedRecord(ctx, owner, ref); err != nil {
			return nil, err
		}
	}
	if !ok {
		return nil, NotUploaded(ref)
	}
	return s.ReadConfirmed(ctx, ref, limit)
}
