package files

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// ConfirmFor is ConfirmWith for files that by uploaded and a change to
// something of owner's uses: the files must be by's, and once the change is
// stored the owner has them too. They count for both, as each keeps them when
// the other goes.
func (s *Service) ConfirmFor(ctx context.Context, by, owner kernel.OwnerID, refs []media.FileRef, store func(RecordFiles) error) error {
	return s.confirmWith(ctx, by, owner, refs, func(added []newFile, record RecordFiles) error {
		sizes := map[string]int64{}
		for _, f := range added {
			sizes[f.ref.SHA256] = f.grant.Size
		}
		theirs, err := s.newTo(ctx, by, owner, refs, sizes)
		if err != nil {
			return err
		}
		return store(func(ctx context.Context, r Recorder) error {
			if err := record(ctx, r); err != nil {
				return err
			}
			for _, rec := range theirs {
				if err := r.SaveFile(ctx, rec); err != nil {
					return err
				}
			}
			return nil
		})
	})
}

// newTo are the records of by's files that owner has none of, checked against
// the owner's room, which confirmWith holds. sizes are those of the files by has no record of yet.
func (s *Service) newTo(ctx context.Context, by, owner kernel.OwnerID, refs []media.FileRef, sizes map[string]int64) ([]*Record, error) {
	if s.quota != nil {
		ctx = s.quota.OneChange(ctx)
	}
	var out []*Record
	var room int64
	seen := map[string]bool{}
	for i, ref := range refs {
		if seen[ref.SHA256] {
			continue
		}
		seen[ref.SHA256] = true
		found, _, err := s.storedRecord(ctx, owner, ref)
		if err != nil {
			return nil, err
		}
		if found {
			continue
		}
		size, ok := sizes[ref.SHA256]
		if !ok {
			rec, err := s.repo.GetFile(ctx, by, ref.SHA256)
			if err != nil {
				return nil, err
			}
			size = rec.Size
		}
		room += size
		if s.quota != nil {
			if err := s.quota.AllowBytes(ctx, owner, room); err != nil {
				return nil, &RefusedFile{i, err}
			}
		}
		out = append(out, s.newRecord(owner, ref, size))
	}
	return out, nil
}
