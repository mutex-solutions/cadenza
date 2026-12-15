package files

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Link lifetimes.
const (
	UploadTTL = 15 * time.Minute
	// DownloadTTL is short so that taking access away works almost at once
	// (R20, ADR-0003); the apps ask for a fresh link when one runs out.
	DownloadTTL = 5 * time.Minute
)

// Record is a stored file known to belong to an owner.
type Record struct {
	Owner     kernel.OwnerID
	SHA256    string
	Size      int64
	Type      string
	Name      string
	CreatedAt time.Time
}

// Repo stores file records.
type Repo interface {
	GetFile(ctx context.Context, owner kernel.OwnerID, sha256 string) (*Record, error)
	// SaveFile inserts a record; an existing record is left as it is.
	SaveFile(ctx context.Context, r *Record) error
	// RecordUpload notes that the session posted a file first.
	RecordUpload(ctx context.Context, owner kernel.OwnerID, sha256, sessionID string, at time.Time) error
	// FileUse is the stored file and whether RecordUpload noted the session for
	// it; the zero Use when the owner has no record of the file.
	FileUse(ctx context.Context, owner kernel.OwnerID, sha256, sessionID string) (Use, error)
	// FileHolders is how many owners keep a record of the file.
	FileHolders(ctx context.Context, sha256 string) (int, error)
}

// Service decides which files need uploading, confirms uploads and signs
// downloads.
type Service struct {
	repo  Repo
	blobs BlobStore
	clock kernel.Clock
	quota Quota
	locks shaLocks
}

// NewService returns the files service over its ports.
func NewService(repo Repo, blobs BlobStore, clock kernel.Clock) *Service {
	return &Service{repo: repo, blobs: blobs, clock: clock}
}

// UseQuota checks each upload of new files against q.
func (s *Service) UseQuota(q Quota) { s.quota = q }

// PrepareUpload returns a signed upload for each file not yet stored.
func (s *Service) PrepareUpload(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) (UploadResponse, error) {
	return s.prepare(ctx, owner, refs, func(ctx context.Context, ref media.FileRef) (bool, error) { return s.stored(ctx, owner, ref) })
}

// Use is how an agent session relates to a stored file.
type Use struct {
	Stored bool  // the owner has a record of it (it was confirmed: posted, answered with, or uploaded by the owner)
	Size   int64 // when stored
	Mine   bool  // this session's post created the record: it uploaded the file first
}

// FileUse is how the session relates to the file (see Use).
func (s *Service) FileUse(ctx context.Context, owner kernel.OwnerID, sha256, sessionID string) (Use, error) {
	return s.repo.FileUse(ctx, owner, sha256, sessionID)
}

// PrepareAgentUpload is PrepareUpload for an agent session. A stored file is
// listed as existing only if this session uploaded it; any other file, stored
// or not, gets a signed upload, so a hash says nothing about what is stored
// or how big it is. (Posting a stored file still works if the agent can read
// a thread that has it: the library checks that when it posts.)
func (s *Service) PrepareAgentUpload(ctx context.Context, owner kernel.OwnerID, sessionID string, refs []media.FileRef) (UploadResponse, error) {
	return s.prepare(ctx, owner, refs, func(ctx context.Context, ref media.FileRef) (bool, error) {
		u, err := s.repo.FileUse(ctx, owner, ref.SHA256, sessionID)
		if err != nil {
			return false, err
		}
		if !s.blobs.VerifiesHash() {
			// A store that takes any bytes under a hash must never be handed
			// an upload for a stored one: it would be overwritten. Saying
			// it exists is the lesser leak (docs/self-hosting.md).
			return s.anyStored(ctx, u, ref.SHA256)
		}
		return u.Mine && (ref.Size == 0 || ref.Size == u.Size), nil
	})
}

// anyStored reports whether the file's bytes are stored, recorded or not.
func (s *Service) anyStored(ctx context.Context, u Use, sha256 string) (bool, error) {
	if u.Stored {
		return true, nil
	}
	_, exists, err := s.blobs.Stat(ctx, sha256)
	if err != nil {
		return false, kernel.Unavailable("file storage is not reachable")
	}
	return exists, nil
}

// ConfirmAgent is Confirm for an agent's post. A file confirmed for the first
// time is recorded as this session's upload.
func (s *Service) ConfirmAgent(ctx context.Context, owner kernel.OwnerID, sessionID string, refs []media.FileRef) error {
	return s.confirm(ctx, owner, refs, func(ctx context.Context, ref media.FileRef) error {
		return s.repo.RecordUpload(ctx, owner, ref.SHA256, sessionID, s.clock.Now())
	})
}

// prepare signs an upload for each file that isExisting says is not there.
func (s *Service) prepare(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef,
	isExisting func(context.Context, media.FileRef) (bool, error)) (UploadResponse, error) {
	if len(refs) == 0 || len(refs) > 100 {
		return UploadResponse{}, kernel.Invalid("send 1 to 100 files, got %d", len(refs))
	}
	out := UploadResponse{Uploads: []Upload{}, Existing: []string{}}
	seen := map[string]bool{}
	var fresh []media.FileRef
	var add int64
	for _, ref := range refs {
		if err := ref.Validate(); err != nil {
			return UploadResponse{}, err
		}
		if seen[ref.SHA256] {
			continue
		}
		seen[ref.SHA256] = true
		stored, err := isExisting(ctx, ref)
		if err != nil {
			return UploadResponse{}, err
		}
		if stored {
			out.Existing = append(out.Existing, ref.SHA256)
			continue
		}
		fresh, add = append(fresh, ref), add+ref.Size
	}
	if s.quota != nil && len(fresh) > 0 {
		if err := s.quota.AllowBytes(ctx, owner, add); err != nil {
			return UploadResponse{}, err
		}
	}
	for _, ref := range fresh {
		up, err := s.blobs.PresignPut(ctx, ref, UploadTTL)
		if err != nil {
			return UploadResponse{}, kernel.Unavailable("file storage is not reachable").WithFix("check the server's storage settings")
		}
		out.Uploads = append(out.Uploads, up)
	}
	return out, nil
}

// stored reports whether ref's bytes exist, recording them for owner if so.
func (s *Service) stored(ctx context.Context, owner kernel.OwnerID, ref media.FileRef) (bool, error) {
	ok, _, err := s.storedNew(ctx, owner, ref)
	return ok, err
}

// storedNew is stored, also reporting whether this call made the record: the
// first time anyone confirmed the file.
func (s *Service) storedNew(ctx context.Context, owner kernel.OwnerID, ref media.FileRef) (ok, created bool, err error) {
	rec, err := s.repo.GetFile(ctx, owner, ref.SHA256)
	if err == nil {
		return ref.Size == 0 || rec.Size == ref.Size, false, nil
	}
	if !kernel.Is(err, kernel.KindNotFound) {
		return false, false, err
	}
	defer s.locks.lock(ref.SHA256)()
	size, exists, err := s.blobs.Stat(ctx, ref.SHA256)
	if err != nil {
		return false, false, kernel.Unavailable("file storage is not reachable")
	}
	if !exists || (ref.Size != 0 && size != ref.Size) {
		return false, false, nil
	}
	typ, name := ref.Type, ref.Name
	if typ == "" {
		typ = media.TypeOctetStream
	}
	if name == "" {
		name = ref.SHA256[:12]
	}
	err = s.repo.SaveFile(ctx, &Record{Owner: owner, SHA256: ref.SHA256, Size: size, Type: typ, Name: name, CreatedAt: s.clock.Now()})
	return err == nil, err == nil, err
}

// Confirm checks every file is stored. A ref with Size 0 matches any size
// (used for image previews, whose size the post does not carry).
func (s *Service) Confirm(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) error {
	return s.confirm(ctx, owner, refs, nil)
}

// confirm checks every file is stored, calling first for each file
// confirmed for the first time.
func (s *Service) confirm(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef, first func(context.Context, media.FileRef) error) error {
	for _, ref := range refs {
		ok, created, err := s.storedNew(ctx, owner, ref)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.Invalid("file %q (%s) is not uploaded", ref.Name, ref.SHA256[:12]).
				WithFix("upload it first: cadenza does this for you; retry the command")
		}
		if created && first != nil {
			if err := first(ctx, ref); err != nil {
				return err
			}
		}
	}
	return nil
}

// DownloadURL signs a link to a file the owner has.
func (s *Service) DownloadURL(ctx context.Context, owner kernel.OwnerID, sha256 string) (FileURL, error) {
	if !media.ValidSHA256(sha256) {
		return FileURL{}, kernel.Invalid("bad sha256")
	}
	rec, err := s.repo.GetFile(ctx, owner, sha256)
	if err != nil {
		return FileURL{}, err
	}
	u, err := s.blobs.PresignGet(ctx, rec.SHA256, rec.Type, rec.Name, DownloadTTL)
	if err != nil {
		return FileURL{}, kernel.Unavailable("file storage is not reachable")
	}
	return u, nil
}

// DropUnused deletes the bytes of each file no owner keeps a record of any
// more. A purge forgets the owner's record first, in its transaction; a
// file another owner still has stays.
func (s *Service) DropUnused(ctx context.Context, sha256s []string) error {
	for _, sha := range sha256s {
		if err := s.dropIfUnused(ctx, sha); err != nil {
			return err
		}
	}
	return nil
}

// dropIfUnused deletes sha's bytes if nobody holds them, with no upload
// recording them in between.
func (s *Service) dropIfUnused(ctx context.Context, sha string) error {
	defer s.locks.lock(sha)()
	n, err := s.repo.FileHolders(ctx, sha)
	if err != nil || n > 0 {
		return err
	}
	return s.blobs.Delete(ctx, sha)
}
