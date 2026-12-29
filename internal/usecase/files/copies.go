package files

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// CopyRecord includes whether a past delete may still take the bytes away.
type CopyRecord struct {
	Record
	Pending bool
}

func (s *Service) copyRecords(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) (map[string]CopyRecord, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	return s.repo.CopyRecords(ctx, owner, hashesOf(refs))
}

// Recorded says which of the files the owner has on record at just the size
// given, with no delete of their bytes under way: they are the owner's without
// another look at their bytes.
func (s *Service) Recorded(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) (map[string]bool, error) {
	records, err := s.copyRecords(ctx, owner, refs)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, ref := range refs {
		if rec, ok := records[ref.SHA256]; ok && !rec.Pending && rec.Size == ref.Size {
			out[ref.SHA256] = true
		}
	}
	return out, nil
}

// CopyDownloads fills the missing drawing sizes first, then signs in post
// order. A name comes from the post, the type from the owner's record.
func (s *Service) CopyDownloads(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef, needSize []int) ([]FileURL, error) {
	records, err := s.copyRecords(ctx, owner, refs)
	if err != nil {
		return nil, err
	}
	for _, i := range needSize {
		rec, ok := records[refs[i].SHA256]
		if !ok {
			return nil, kernel.NotFound("file not found")
		}
		refs[i].Size = rec.Size
	}
	urls := make([]FileURL, len(refs))
	for i, ref := range refs {
		if !media.ValidSHA256(ref.SHA256) {
			return nil, kernel.Invalid("bad sha256")
		}
		rec, ok := records[ref.SHA256]
		if !ok {
			return nil, kernel.NotFound("file not found")
		}
		urls[i], err = s.signDownload(ctx, &rec.Record, ref.Name)
		if err != nil {
			return nil, err
		}
	}
	return urls, nil
}

// CopyReader reads a confirmed drawing or one of its pictures during validation.
type CopyReader func(context.Context, string, int64) ([]byte, error)

// ConfirmCopy checks an already stored set in one read. For uploads and
// uncertain deletes use the ordinary path from the start, including proof,
// storage checks, quota and the names kept on partial failure. The transaction
// must still hold every file with KeepFiles before saving the copy.
func (s *Service) ConfirmCopy(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) (CopyReader, error) {
	if err := checkRefs(refs); err != nil {
		return nil, err
	}
	records, err := s.copyRecords(ctx, owner, refs)
	if err != nil {
		return nil, err
	}
	for _, ref := range refs {
		rec, ok := records[ref.SHA256]
		if !ok || rec.Pending || !sizeMatches(ref.Size, rec.Size) {
			if err := s.Confirm(ctx, owner, refs); err != nil {
				return nil, err
			}
			return func(ctx context.Context, h string, limit int64) ([]byte, error) { return s.Read(ctx, owner, h, limit) }, nil
		}
	}
	return func(ctx context.Context, h string, limit int64) ([]byte, error) {
		rec, ok := records[h]
		if !ok {
			return nil, kernel.NotFound("file not found")
		}
		return s.readRecord(ctx, &rec.Record, limit)
	}, nil
}
