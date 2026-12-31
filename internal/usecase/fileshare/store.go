package fileshare

import (
	"context"
	"errors"
	"io"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// reader reads files from inside f.
func reader(f *cadenzafile.File) library.ReadImported {
	return func(_ context.Context, ref media.FileRef, limit int64) ([]byte, error) {
		if size := f.Size(ref.SHA256); size > limit {
			return nil, kernel.Invalid("%s %s", ref.Name, media.Over(size, limit))
		}
		rc, err := f.OpenFile(ref.SHA256)
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(rc)
	}
}

// fromFile are the files f brings of those the artifact shows, named where the
// manifest names them: the owner holds all of their bytes in the .cadenza file.
// One a template shows that f doesn't bring has to be the owner's already.
func (s *Service) fromFile(ctx context.Context, owner kernel.OwnerID, f *cadenzafile.File, shown []media.FileRef) ([]media.FileRef, error) {
	brought := map[string]bool{}
	for _, sha := range f.Hashes() {
		brought[sha] = true
	}
	uses := map[string]bool{}
	var others []media.FileRef
	for _, ref := range shown {
		if err := media.RefuseSecretFile(ref.Name); err != nil {
			return nil, err
		}
		if !brought[ref.SHA256] {
			others = append(others, ref)
			continue
		}
		if ref.Size != 0 && ref.Size != f.Size(ref.SHA256) {
			return nil, kernel.Invalid("not a valid Cadenza file: %q has another size", ref.Name)
		}
		uses[ref.SHA256] = true
	}
	for _, ref := range others {
		if err := s.d.Files.Confirm(ctx, owner, []media.FileRef{ref}); err != nil {
			if kernel.HasReason(err, kernel.ReasonNotUploaded) {
				return nil, missingPicture(shown, ref, err)
			}
			return nil, err
		}
	}
	var out []media.FileRef
	for _, ref := range f.Files() {
		if uses[ref.SHA256] {
			out = append(out, ref)
		}
	}
	for _, sha := range f.Hashes() {
		if uses[sha] {
			out = append(out, media.FileRef{SHA256: sha, Size: f.Size(sha)})
		}
	}
	return out, nil
}

// Earlier exports named a note block's pictures but left their bytes out.
func missingPicture(shown []media.FileRef, missing media.FileRef, err error) error {
	for _, ref := range shown {
		if ref.Block == nil {
			continue
		}
		for _, p := range ref.Block.Pictures {
			if missing.SHA256 == p.SHA256 || missing.SHA256 == p.PreviewSHA256 {
				return kernel.Invalid("this file was made by an older version and lacks a picture (%s)", p.Name).
					WithFix("ask for a new export")
			}
		}
	}
	return err
}

// store stores the files refs of f as the owner's together with what use
// stores, text bytes of it, all or none.
func (s *Service) store(ctx context.Context, owner kernel.OwnerID, f *cadenzafile.File, refs []media.FileRef, text int64, use func(files.RecordFiles) error) error {
	written, err := s.writeFiles(ctx, owner, f, refs, text, use)
	if err != nil {
		return errors.Join(err, s.dropFiles(ctx, written))
	}
	return nil
}

// distinct are the hashes of refs, each once.
func distinct(refs []media.FileRef) []string {
	var hashes []string
	listed := map[string]bool{}
	for _, ref := range refs {
		if !listed[ref.SHA256] {
			listed[ref.SHA256] = true
			hashes = append(hashes, ref.SHA256)
		}
	}
	return hashes
}

// writeFiles writes the files, has AdoptWith record them, and returns those storage
// lacked.
func (s *Service) writeFiles(ctx context.Context, owner kernel.OwnerID, f *cadenzafile.File, refs []media.FileRef, text int64, use func(files.RecordFiles) error) (written []string, err error) {
	hashes := distinct(refs)
	defer s.d.Files.LockFiles(hashes)()
	recorded, err := s.d.Files.Recorded(ctx, owner, refs)
	if err != nil {
		return nil, err
	}
	if s.d.Quota != nil {
		total := text
		for _, sha := range hashes {
			if !recorded[sha] {
				total += f.Size(sha)
			}
		}
		if err := s.d.Quota.AllowBytes(ctx, owner, total); err != nil {
			return nil, err
		}
	}
	for _, sha := range hashes {
		isNew, err := s.storeFile(ctx, f, sha, recorded[sha])
		if isNew {
			written = append(written, sha)
		}
		if err != nil {
			return written, err
		}
	}
	return written, s.d.Files.AdoptWith(ctx, owner, refs, text, use)
}

// dropFiles removes bytes that were written but not recorded, also when the
// request they were written for has ended.
func (s *Service) dropFiles(ctx context.Context, written []string) error {
	if len(written) == 0 {
		return nil
	}
	return s.d.Files.DropWritten(context.WithoutCancel(ctx), written)
}

// storeFile stores one of the file's files. Bytes already stored are still
// read from the .cadenza file and checked against their hash, unless the owner
// has them on record: opening a file whose manifest only names a hash must not
// hand the owner someone else's bytes. isNew says that this call wrote them, or
// may have when storage didn't answer.
func (s *Service) storeFile(ctx context.Context, f *cadenzafile.File, sha string, recorded bool) (isNew bool, err error) {
	if recorded {
		if got, exists, err := s.d.Blobs.Stat(ctx, sha); err != nil || exists && got == f.Size(sha) {
			return false, err
		}
	}
	ok, err := s.stored(ctx, sha, f.Size(sha))
	if err != nil {
		return false, err
	}
	rc, err := f.OpenFile(sha)
	if err != nil {
		return false, missingAttachment()
	}
	defer rc.Close()
	entry := &attachmentReader{Reader: rc}
	if ok {
		_, err = io.Copy(io.Discard, entry)
	} else {
		src := &files.MissingBlob{Reader: entry}
		err = s.d.Blobs.WriteBlob(ctx, sha, f.Size(sha), src)
		isNew = !src.Reused && !kernel.Is(err, kernel.KindInvalid) // refused bytes are never stored
	}
	if entry.damaged {
		return false, missingAttachment()
	}
	return isNew, err
}

func missingAttachment() error { return kernel.Invalid("a file isn't in this .cadenza") }

// Storage may wrap or replace a read error. Remember which failures came
// from the archive so genuine storage errors still reach the caller.
type attachmentReader struct {
	io.Reader
	damaged bool
}

func (r *attachmentReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		r.damaged = true
	}
	return n, err
}

// stored reports whether storage has the file's bytes. Storage that takes any
// bytes under a hash is read to know; any other only answers how big they are.
func (s *Service) stored(ctx context.Context, sha string, size int64) (bool, error) {
	if !s.d.Blobs.VerifiesHash() {
		return files.StoredBytes(ctx, s.d.Blobs.ReadBlob, sha, size)
	}
	got, exists, err := s.d.Blobs.Stat(ctx, sha)
	return exists && got == size, err
}
