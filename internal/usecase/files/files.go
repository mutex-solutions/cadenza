package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Link lifetimes.
const (
	UploadTTL = 15 * time.Minute
	// UploadGrantTTL is how long after an upload was handed out its file
	// can be confirmed (posted, attached) for the first time.
	UploadGrantTTL = 24 * time.Hour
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

// Grant is an upload handed to an owner: what size it covers and the id its
// PUT must record on the stored blob so confirming proves that upload wrote
// the bytes.
type Grant struct {
	Size     int64
	UploadID string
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
	// GrantUpload notes that the owner was handed an upload of the file at
	// this size under g.UploadID (replacing an earlier grant) and drops the
	// owner's grants made before expired.
	GrantUpload(ctx context.Context, owner kernel.OwnerID, sha256 string, g Grant, at, expired time.Time) error
	// UploadGrant is the owner's upload grant for the file made at or after
	// since; a NotFound error if there is none.
	UploadGrant(ctx context.Context, owner kernel.OwnerID, sha256 string, since time.Time) (Grant, error)
	// ConsumeUploadGrant drops the owner's grant for the file when its id is
	// uploadID, once the file is recorded.
	ConsumeUploadGrant(ctx context.Context, owner kernel.OwnerID, sha256, uploadID string) error
}

// Service decides which files need uploading, confirms uploads and signs
// downloads.
type Service struct {
	repo    Repo
	blobs   BlobStore
	clock   kernel.Clock
	quota   Quota
	dropper *Dropper
	// quotaLocks serializes one owner's quota check with the record that
	// charges it, so concurrent confirms cannot both fit under the limit.
	// Other paths that add stored bytes (fileshare open/export, account
	// import) check quota before their own writes and are not serialized by
	// this lock.
	quotaLocks shaLocks
}

// NewService returns the files service over its ports.
func NewService(repo Repo, blobs BlobStore, clock kernel.Clock) *Service {
	return &Service{repo: repo, blobs: blobs, clock: clock, dropper: NewDropper(repo, blobs)}
}

// UseDropper shares a dropper, and its locks, with another context's blob
// writes and cleanup (account import).
func (s *Service) UseDropper(d *Dropper) {
	if d != nil {
		s.dropper = d
	}
}

// UseQuota checks each upload of new files against q.
func (s *Service) UseQuota(q Quota) { s.quota = q }

// PrepareUpload returns a signed upload for each file the owner has no
// record of. Bytes another account stored are never listed as existing: the
// owner uploads them like anyone else, so a hash alone gets no one a file.
func (s *Service) PrepareUpload(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) (UploadResponse, error) {
	return s.prepare(ctx, owner, refs, func(ctx context.Context, ref media.FileRef) (bool, error) {
		rec, err := s.repo.GetFile(ctx, owner, ref.SHA256)
		if kernel.Is(err, kernel.KindNotFound) {
			return false, nil
		}
		return err == nil && rec.Size == ref.Size, err
	})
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
		return u.Mine && (ref.Size == 0 || ref.Size == u.Size), nil
	})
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
		up, err := s.grantUpload(ctx, owner, ref)
		if err != nil {
			return UploadResponse{}, err
		}
		out.Uploads = append(out.Uploads, up)
	}
	return out, nil
}

// grantUpload signs an upload of ref and notes it for owner, so confirming
// the file later records it as the owner's.
func (s *Service) grantUpload(ctx context.Context, owner kernel.OwnerID, ref media.FileRef) (Upload, error) {
	uploadID := kernel.NewID("u")
	up, err := s.presignPut(ctx, uploadID, ref)
	if err != nil {
		return Upload{}, kernel.Unavailable("file storage is not reachable").WithFix("check the server's storage settings")
	}
	now := s.clock.Now()
	return up, s.repo.GrantUpload(ctx, owner, ref.SHA256, Grant{Size: ref.Size, UploadID: uploadID}, now, now.Add(-UploadGrantTTL))
}

// presignPut signs ref's upload. A store that takes any bytes under a hash
// gets bytes it already holds at a spare key instead, so the upload can't
// replace someone's file; the answer looks the same either way, so it says
// nothing about what another account stored.
func (s *Service) presignPut(ctx context.Context, uploadID string, ref media.FileRef) (Upload, error) {
	if s.blobs.VerifiesHash() {
		return s.blobs.PresignPut(ctx, uploadID, ref, UploadTTL)
	}
	u, ok := s.blobs.(UncheckedStore)
	if !ok {
		return Upload{}, errors.New("a store that can't check uploads must implement UncheckedStore")
	}
	_, exists, err := s.blobs.Stat(ctx, ref.SHA256)
	if err != nil {
		return Upload{}, err
	}
	if exists {
		return u.PresignStagedPut(ctx, uploadID, ref, UploadTTL)
	}
	return s.blobs.PresignPut(ctx, uploadID, ref, UploadTTL)
}

// storedNew reports whether the owner has ref's bytes, recording them if
// the owner uploaded them and this is the first time they are confirmed
// (created). Bytes stored for another account count only after this owner's
// grant wrote them: the blob's upload proof must be this grant's id, at the
// size granted. Knowing a hash, with or without a size, claims nothing.
func (s *Service) storedNew(ctx context.Context, owner kernel.OwnerID, ref media.FileRef) (ok, created bool, err error) {
	found, ok, err := s.storedRecord(ctx, owner, ref)
	if err != nil || found {
		return ok, false, err
	}
	grant, err := s.repo.UploadGrant(ctx, owner, ref.SHA256, s.clock.Now().Add(-UploadGrantTTL))
	if kernel.Is(err, kernel.KindNotFound) {
		return s.storedAfterGrantGone(ctx, owner, ref)
	}
	if err != nil {
		return false, false, err
	}
	if grant.UploadID == "" {
		return false, false, nil
	}
	defer s.dropper.Lock(ref.SHA256)()
	// Another confirm may have recorded this file while we waited for the
	// lock: then it is already stored and nothing new is charged.
	if found, ok, err := s.storedRecord(ctx, owner, ref); err != nil || found {
		return ok, false, err
	}
	size, matched, err := s.uploadMatchesGrant(ctx, ref, grant)
	if err != nil || !matched {
		return false, false, err
	}
	// Quota is checked again at the moment a record is committed, not only
	// when the upload was prepared: many prepared grants must not all confirm
	// past the limit, and a file already recorded costs nothing.
	if s.quota != nil {
		defer s.quotaLocks.lock(string(owner))()
		if err := s.quota.AllowBytes(ctx, owner, size); err != nil {
			return false, false, err
		}
	}
	ok, created, err = s.record(ctx, owner, ref, size)
	if err != nil || !created {
		return ok, created, err
	}
	if err := s.repo.ConsumeUploadGrant(ctx, owner, ref.SHA256, grant.UploadID); err != nil {
		return false, false, err
	}
	return ok, created, nil
}

// storedRecord reports whether the owner already has ref's record and
// whether its size matches ref (Size 0 matches any size).
func (s *Service) storedRecord(ctx context.Context, owner kernel.OwnerID, ref media.FileRef) (found, ok bool, err error) {
	rec, err := s.repo.GetFile(ctx, owner, ref.SHA256)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return true, sizeMatches(ref.Size, rec.Size), nil
}

// storedAfterGrantGone handles a missing grant: a concurrent confirm may
// have just recorded the file and consumed it, in which case the owner has
// the row now and this confirm succeeds too.
func (s *Service) storedAfterGrantGone(ctx context.Context, owner kernel.OwnerID, ref media.FileRef) (ok, created bool, err error) {
	found, ok, err := s.storedRecord(ctx, owner, ref)
	if err != nil || !found {
		return false, false, err
	}
	return ok, false, nil
}

// blobMatchesGrant reports whether the stored blob exists at the size
// granted (and expected by ref) and carries grant's upload id as its proof.
func (s *Service) blobMatchesGrant(ctx context.Context, ref media.FileRef, grant Grant) (size int64, matched bool, err error) {
	size, uploadID, exists, err := s.blobs.UploadProof(ctx, ref.SHA256)
	if err != nil {
		return 0, false, kernel.Unavailable("file storage is not reachable")
	}
	if !exists || size != grant.Size || !sizeMatches(ref.Size, size) || uploadID != grant.UploadID {
		return 0, false, nil
	}
	return size, true, nil
}

// uploadMatchesGrant is blobMatchesGrant, checked by the server itself on a
// store that takes any bytes under a hash: bytes the grant put under the
// file's key are kept only if they have its hash, and bytes it put at the
// spare key (the file was already stored) count if they have the hash too.
// Either way the bytes are read once, so the answer and its timing are the
// same whether or not another account had the file.
func (s *Service) uploadMatchesGrant(ctx context.Context, ref media.FileRef, grant Grant) (int64, bool, error) {
	size, matched, err := s.blobMatchesGrant(ctx, ref, grant)
	if err != nil || s.blobs.VerifiesHash() {
		return size, matched, err
	}
	u, ok := s.blobs.(UncheckedStore)
	if !ok {
		return 0, false, nil
	}
	if !matched {
		return s.stagedMatchesGrant(ctx, u, ref, grant)
	}
	same, err := hasHash(func() (io.ReadCloser, error) { return u.ReadBlob(ctx, ref.SHA256) }, ref.SHA256, size)
	if err != nil || same {
		return size, same, err
	}
	// This grant wrote other bytes under the hash: drop them unless someone
	// holds the file (a race the store can't prevent), so the hash is free
	// for its real bytes.
	if n, err := s.repo.FileHolders(ctx, ref.SHA256); err != nil || n > 0 {
		return 0, false, err
	}
	if err := s.blobs.Delete(ctx, ref.SHA256); err != nil {
		return 0, false, kernel.Unavailable("file storage is not reachable")
	}
	return 0, false, nil
}

// stagedMatchesGrant reports whether the grant's spare key holds the file's
// bytes at the size granted while the file is still stored, and removes the
// spare key: the stored copy already has those bytes.
func (s *Service) stagedMatchesGrant(ctx context.Context, u UncheckedStore, ref media.FileRef, grant Grant) (int64, bool, error) {
	if grant.Size <= 0 || !sizeMatches(ref.Size, grant.Size) {
		return 0, false, nil
	}
	same, err := hasHash(func() (io.ReadCloser, error) { return u.ReadStaged(ctx, grant.UploadID) }, ref.SHA256, grant.Size)
	if err != nil {
		return 0, false, err
	}
	if err := u.DeleteStaged(ctx, grant.UploadID); err != nil {
		return 0, false, kernel.Unavailable("file storage is not reachable")
	}
	if !same {
		return 0, false, nil
	}
	size, exists, err := s.blobs.Stat(ctx, ref.SHA256)
	if err != nil {
		return 0, false, kernel.Unavailable("file storage is not reachable")
	}
	return size, exists && size == grant.Size, nil
}

// hasHash reports whether the bytes open returns are exactly size long and
// have the SHA-256 sha. Bytes that aren't there are a plain no.
func hasHash(open func() (io.ReadCloser, error), sha string, size int64) (bool, error) {
	rc, err := open()
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	if err != nil {
		return false, kernel.Unavailable("file storage is not reachable")
	}
	defer rc.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(rc, size+1))
	if err != nil {
		return false, kernel.Unavailable("file storage is not reachable")
	}
	return n == size && hex.EncodeToString(h.Sum(nil)) == sha, nil
}

// sizeMatches reports whether a stored size satisfies want; zero means any.
func sizeMatches(want, stored int64) bool {
	return want == 0 || want == stored
}

// Adopt records files whose bytes the server itself wrote for the owner
// (an export, or the files inside a .cadenza file the owner opened), after
// checking they are stored at their size.
func (s *Service) Adopt(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) error {
	for _, ref := range refs {
		size, exists, err := s.blobs.Stat(ctx, ref.SHA256)
		if err != nil {
			return kernel.Unavailable("file storage is not reachable")
		}
		if !exists || (ref.Size != 0 && size != ref.Size) {
			return kernel.Invalid("file %s is not stored", ref.SHA256[:12])
		}
		if _, _, err := s.record(ctx, owner, ref, size); err != nil {
			return err
		}
	}
	return nil
}

// record saves the owner's record of a stored file.
func (s *Service) record(ctx context.Context, owner kernel.OwnerID, ref media.FileRef, size int64) (ok, created bool, err error) {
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
// confirmed for the first time. If a later file fails, earlier files stay
// recorded; the error says which ones so the caller knows what is already
// kept.
func (s *Service) confirm(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef, first func(context.Context, media.FileRef) error) error {
	var kept []string
	for _, ref := range refs {
		ok, created, err := s.storedNew(ctx, owner, ref)
		if err != nil {
			return withKeptHint(err, kept)
		}
		if !ok {
			return kernel.Invalid("file %q (%s) is not uploaded", ref.Name, ref.SHA256[:12]).
				WithFix("upload it first: cadenza does this for you; retry the command")
		}
		if created {
			kept = append(kept, ref.Name)
			if first != nil {
				if err := first(ctx, ref); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// withKeptHint adds the names of files already recorded before a later
// failure, keeping the error's kind and original fix text.
func withKeptHint(err error, kept []string) error {
	if len(kept) == 0 {
		return err
	}
	var ke *kernel.Error
	if !errors.As(err, &ke) {
		return err
	}
	names := make([]string, len(kept))
	for i, name := range kept {
		if name == "" {
			name = "file"
		}
		names[i] = fmt.Sprintf("%q", name)
	}
	out := *ke
	hint := "already stored and counted toward the quota: " + strings.Join(names, ", ")
	if out.Fix == "" {
		out.Fix = hint
	} else {
		out.Fix += "; " + hint
	}
	return &out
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
	return s.dropper.DropUnused(ctx, sha256s)
}
