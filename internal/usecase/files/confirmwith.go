// Confirming files together with the change that uses them: a change that is
// refused leaves no record, so it costs no storage.

package files

import (
	"context"
	"log/slog"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Recorder stores what makes an uploaded file the owner's: the file's record,
// and the end of the grant it came by.
type Recorder interface {
	// SaveFile inserts a record; an existing record is left as it is.
	SaveFile(ctx context.Context, r *Record) error
	// ConsumeUploadGrant drops the owner's grant for the file when its id is
	// uploadID, once the file is recorded.
	ConsumeUploadGrant(ctx context.Context, owner kernel.OwnerID, sha256, uploadID string) error
}

// RecordFiles writes the records of the files a change uses for the first time,
// in the change's own transaction.
type RecordFiles func(ctx context.Context, r Recorder) error

// RefusedFile is why a file can't be used, with its place in the list given.
type RefusedFile struct {
	At  int
	Err error
}

func (e *RefusedFile) Error() string { return e.Err.Error() }

// Unwrap is the reason.
func (e *RefusedFile) Unwrap() error { return e.Err }

// newFile is an uploaded file the owner has no record of yet.
type newFile struct {
	ref   media.FileRef
	grant Grant
}

// ConfirmWith is Confirm for a change that is stored whole or not at all. It
// checks every file, then calls store, which passes its transaction to the
// function it gets before it stores a use of the files. Until store returns no
// sweep drops the new files' bytes and no other upload uses up the room they
// were checked against. A file that is refused is a RefusedFile, and store is
// not called.
func (s *Service) ConfirmWith(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef, store func(RecordFiles) error) error {
	return s.confirmWith(ctx, owner, "", refs, func(_ []newFile, record RecordFiles) error { return store(record) })
}

// confirmWith is ConfirmWith whose store also learns which files are new. With
// also, store records the files for that account too, so what they are checked
// against is held for both.
func (s *Service) confirmWith(ctx context.Context, owner, also kernel.OwnerID, refs []media.FileRef, store func([]newFile, RecordFiles) error) error {
	for i := range refs {
		if err := checkRefs(refs[i : i+1]); err != nil {
			return &RefusedFile{i, err}
		}
	}
	unknown, err := s.unrecorded(ctx, owner, refs)
	if err != nil {
		return err
	}
	accounts := []string{string(owner)}
	if also != "" {
		unknown, accounts = hashesOf(refs), append(accounts, string(also))
	}
	if len(unknown) > 0 {
		// Keep sweeps out through the picture checks and the commit: until
		// then the new files have no record to protect their bytes.
		defer s.dropper.locks.lockAll(unknown)()
		if s.quota != nil {
			defer s.quotaLocks.lockAll(accounts)()
		}
	}
	added, err := s.checkNew(ctx, owner, refs, unknown)
	if err != nil {
		return err
	}
	err = store(added, func(ctx context.Context, r Recorder) error {
		for _, f := range added {
			if err := r.SaveFile(ctx, s.newRecord(owner, f.ref, f.grant.Size)); err != nil {
				return err
			}
			if err := endGrantIn(ctx, r, owner, "", f.ref, f.grant); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err // the uploads stay as they are, for the next try
	}
	for _, f := range added {
		if err := s.dropSpare(ctx, f.grant); err != nil {
			// The change is stored; the spare bytes only take room.
			slog.WarnContext(ctx, "removing the spare bytes of an upload", "error", err)
		}
	}
	return nil
}

func hashesOf(refs []media.FileRef) []string {
	out := make([]string, len(refs))
	for i, ref := range refs {
		out[i] = ref.SHA256
	}
	return out
}

// A pending delete still requires a check of the bytes, in input order.
func (s *Service) recorded(ctx context.Context, owner kernel.OwnerID, ref media.FileRef, records map[string]CopyRecord) (found, ok bool, err error) {
	rec, found := records[ref.SHA256]
	if rec.Pending {
		return s.storedRecord(ctx, owner, ref)
	}
	return found, found && sizeMatches(ref.Size, rec.Size), nil
}

// unrecorded are the hashes of the files the owner has no record of.
func (s *Service) unrecorded(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) ([]string, error) {
	records, err := s.copyRecords(ctx, owner, refs)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, ref := range refs {
		found, _, err := s.recorded(ctx, owner, ref, records)
		if err != nil {
			return nil, err
		}
		if !found {
			out = append(out, ref.SHA256)
		}
	}
	return out, nil
}

// checkNew checks each file is the owner's, on record or by an upload, and
// that the new ones fit in the account. The caller holds the locks of those
// in locked: one whose record went only now counts as gone.
func (s *Service) checkNew(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef, locked []string) ([]newFile, error) {
	// Read again after taking the locks: a record may have appeared or gone.
	records, err := s.copyRecords(ctx, owner, refs)
	if err != nil {
		return nil, err
	}
	if s.quota != nil {
		ctx = s.quota.OneChange(ctx)
	}
	var added []newFile
	sizes := map[string]int64{} // of the new files
	var room int64
	for i, ref := range refs {
		if size, ok := sizes[ref.SHA256]; ok {
			if !sizeMatches(ref.Size, size) {
				return nil, &RefusedFile{i, NotUploaded(ref)}
			}
			continue
		}
		found, ok, err := s.recorded(ctx, owner, ref, records)
		if err != nil {
			return nil, err
		}
		if found && ok {
			continue
		}
		if found || !slices.Contains(locked, ref.SHA256) {
			return nil, &RefusedFile{i, NotUploaded(ref)}
		}
		grant, ok, err := s.uploaded(ctx, owner, ref)
		if err != nil {
			return nil, &RefusedFile{i, err}
		}
		if !ok {
			return nil, &RefusedFile{i, NotUploaded(ref)}
		}
		room += grant.Size
		if s.quota != nil {
			if err := s.quota.AllowBytes(ctx, owner, room); err != nil {
				return nil, &RefusedFile{i, err}
			}
		}
		sizes[ref.SHA256] = grant.Size
		added = append(added, newFile{ref, grant})
	}
	return added, nil
}

// uploaded finds the owner's grant that brought the file's bytes.
func (s *Service) uploaded(ctx context.Context, owner kernel.OwnerID, ref media.FileRef) (Grant, bool, error) {
	grants, err := s.repo.UploadGrants(ctx, owner, ref.SHA256, s.clock.Now().Add(-UploadGrantTTL))
	if err != nil || len(grants) == 0 {
		return Grant{}, false, err
	}
	return s.uploadMatchesGrant(ctx, ref, grants, "")
}
