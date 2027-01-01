package files

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Adopt records files whose bytes the server itself wrote for the owner
// and nothing uses (an export), after checking they are stored at their size.
// All are recorded or, when there is no room for the new ones, none.
func (s *Service) Adopt(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) error {
	allow := func(add int64) error { return s.quota.AllowKept(ctx, owner, add) }
	return s.adopt(ctx, owner, refs, 0, allow, func(record RecordFiles) error { return record(ctx, s.repo) })
}

// AdoptWith is Adopt for the files inside a .cadenza file and the change that
// uses them, stored whole or not at all: store passes its transaction to the function it gets, before
// it stores a use of the files. text is how many bytes of the account's room
// the change takes beside the files. Until store returns no sweep drops their bytes
// and nothing else uses up the room they were checked against.
func (s *Service) AdoptWith(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef, text int64, store func(RecordFiles) error) error {
	allow := func(add int64) error { return s.quota.AllowBytes(ctx, owner, add) }
	return s.adopt(ctx, owner, refs, text, allow, store)
}

func (s *Service) adopt(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef, text int64, allow func(int64) error, store func(RecordFiles) error) error {
	if err := checkRefs(refs); err != nil {
		return err
	}
	// Until they are recorded, the bytes aren't dropped as unused.
	defer s.LockFiles(hashesOf(refs))()
	sizes := map[string]int64{}
	var once []media.FileRef
	for _, ref := range refs {
		size, seen := sizes[ref.SHA256]
		if !seen {
			var err error
			if size, err = s.adoptable(ctx, ref.SHA256); err != nil {
				return err
			}
			sizes[ref.SHA256], once = size, append(once, ref)
		}
		if !sizeMatches(ref.Size, size) {
			return notStored(ref.SHA256)
		}
	}
	if s.quota != nil {
		defer s.quotaLocks.lock(string(owner))()
		if err := s.allowNew(ctx, owner, once, sizes, text, allow); err != nil {
			return err
		}
	}
	return store(func(ctx context.Context, r Recorder) error {
		for _, ref := range once {
			if err := r.SaveFile(ctx, s.newRecord(owner, ref, sizes[ref.SHA256])); err != nil {
				return err
			}
		}
		return nil
	})
}

// LockFiles keeps the bytes of files from being dropped as unused until its
// unlock, for a caller that writes them and then has them adopted.
func (s *Service) LockFiles(sha256s []string) func() { return s.dropper.LockFiles(sha256s) }

// adoptable is the size of a stored file that may be recorded now. The caller
// holds LockFiles for it.
func (s *Service) adoptable(ctx context.Context, sha256 string) (int64, error) {
	size, exists, err := s.blobs.Stat(ctx, sha256)
	if err != nil {
		return 0, kernel.Unavailable("file storage is not reachable")
	}
	if !exists {
		return 0, notStored(sha256)
	}
	return size, s.dropper.Settled(ctx, sha256)
}

func notStored(sha256 string) error { return kernel.Invalid("file %s is not stored", sha256[:12]) }

// allowNew checks that the files the owner has no record of, and text more
// bytes, fit in the account. The caller holds the owner's quota lock until they are recorded.
func (s *Service) allowNew(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef, sizes map[string]int64, text int64, allow func(int64) error) error {
	records, err := s.copyRecords(ctx, owner, refs)
	if err != nil {
		return err
	}
	add := text
	for _, ref := range refs {
		if _, ok := records[ref.SHA256]; !ok {
			add += sizes[ref.SHA256]
		}
	}
	if add == 0 {
		return nil
	}
	return allow(add)
}
