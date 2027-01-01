package files

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Link lifetimes.
const (
	// UploadTTL is how long an upload can be started, beside the time that
	// what goes up with it may take (startWithin).
	UploadTTL = 15 * time.Minute
	// maxUploadTTL leaves a file that was started late the rest of its grant.
	maxUploadTTL = UploadGrantTTL / 2
	// slowestUpload is the least speed counted on, in bytes per second.
	slowestUpload = 2 << 10
	// UploadGrantTTL is how long after an upload was handed out its file
	// can be confirmed (posted, attached) for the first time.
	UploadGrantTTL = 24 * time.Hour
	// UploadAccountingTime keeps expired grants in the unfinished byte count.
	UploadAccountingTime = 30 * 24 * time.Hour
	// DownloadTTL is short so that taking access away works almost at once;
	// the apps ask for a fresh link when one runs out.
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
// the bytes. SessionID is the agent session it was handed to, "" for the owner.
type Grant struct {
	Size      int64
	UploadID  string
	SessionID string
	// spare is set once the upload was found at the grant's spare key.
	spare bool
}

// Repo stores file records.
type Repo interface {
	PictureSettings
	Recorder
	// CopyRecords returns just the records this owner has, keyed by hash.
	CopyRecords(ctx context.Context, owner kernel.OwnerID, hashes []string) (map[string]CopyRecord, error)
	GetFile(ctx context.Context, owner kernel.OwnerID, sha256 string) (*Record, error)
	// RecordUpload notes that the session posted a file first.
	RecordUpload(ctx context.Context, owner kernel.OwnerID, sha256, sessionID string, at time.Time) error
	// FileUse is the stored file and whether RecordUpload noted the session for
	// it; the zero Use when the owner has no record of the file.
	FileUse(ctx context.Context, owner kernel.OwnerID, sha256, sessionID string) (Use, error)
	// FileHolders is how many owners keep a record of the file.
	FileHolders(ctx context.Context, sha256 string) (int, error)
	// FilesNamed are those of the files that anything stored names, in any
	// account and any spelling, record or not. It reads the whole database as
	// it is at one moment.
	FilesNamed(ctx context.Context, sha256s []string) (map[string]bool, error)
	// MarkDeletion notes that the file's bytes are about to be deleted, and
	// ClearDeletion that storage confirmed it. DeletionPending is whether a
	// mark is left: a delete that wasn't confirmed may still be carried out.
	MarkDeletion(ctx context.Context, sha256 string) error
	ClearDeletion(ctx context.Context, sha256 string) error
	DeletionPending(ctx context.Context, sha256 string) (bool, error)
	// GrantUpload notes that the owner was handed an upload of the file at
	// this size under g.UploadID, beside its other grants, and drops the
	// owner's grants made before expired.
	GrantUpload(ctx context.Context, owner kernel.OwnerID, sha256 string, g Grant, at, expired time.Time) error
	// UploadGrants are the owner's upload grants for the file made at or
	// after since, newest first.
	UploadGrants(ctx context.Context, owner kernel.OwnerID, sha256 string, since time.Time) ([]Grant, error)
	// UploadOpen reports whether anybody was handed an upload of the file at or
	// after since and has not used it up.
	UploadOpen(ctx context.Context, sha256 string, since time.Time) (bool, error)
	// UnfinishedBytes is the size of the files the owner was handed an upload
	// of at or after since and has no record of, each file once.
	UnfinishedBytes(ctx context.Context, owner kernel.OwnerID, since time.Time) (int64, error)
	// GrantedBytes is the size of every upload the owner was handed at or
	// after since and has not used up, also several of one file.
	GrantedBytes(ctx context.Context, owner kernel.OwnerID, since time.Time) (int64, error)
	// UploadGrantTime is when the owner was handed the upload that has skip
	// newer ones, of those handed out at or after since and not used up; the
	// zero time when there are no more than skip.
	UploadGrantTime(ctx context.Context, owner kernel.OwnerID, since time.Time, skip int) (time.Time, error)
	// DropUploadGrants drops the grants of all owners made before expired, and
	// returns how many.
	DropUploadGrants(ctx context.Context, expired time.Time) (int64, error)
}

// Service decides which files need uploading, confirms uploads and signs
// downloads.
type Service struct {
	repo    Repo
	blobs   BlobStore
	clock   kernel.Clock
	quota   Quota
	dropper *Dropper
	// quotaLocks serializes one owner's quota check with the record or the
	// upload grants that charge it, so concurrent calls cannot both fit under
	// the limit. It is taken after the dropper's locks, never before.
	// They are the dropper's rooms, which an account import takes too
	// (Dropper.LockRoom).
	quotaLocks *ownerLocks
}

// NewService returns the files service over its ports.
func NewService(repo Repo, blobs BlobStore, clock kernel.Clock) *Service {
	s := &Service{repo: repo, blobs: blobs, clock: clock}
	s.UseDropper(NewDropper(repo, blobs))
	return s
}

// UseDropper shares a dropper, and its locks, with another context's blob
// writes and cleanup (account import).
func (s *Service) UseDropper(d *Dropper) {
	if d != nil {
		d.useClock(s.clock)
		s.dropper, s.quotaLocks = d, &d.rooms
	}
}

// UseQuota checks each upload of new files against q.
func (s *Service) UseQuota(q Quota) { s.quota = q }

// PrepareUpload returns a signed upload for each file the owner has no
// record of. Bytes another account stored are never listed as existing: the
// owner uploads them like anyone else, so a hash alone gets no one a file.
func (s *Service) PrepareUpload(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) (UploadResponse, error) {
	return s.prepareStored(ctx, owner, refs, maxOpenGrants+personsGrants)
}

// PrepareCopyUpload uses the owner's stored files but not the extra uploads
// kept for a person working in the app.
func (s *Service) PrepareCopyUpload(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) (UploadResponse, error) {
	return s.prepareStored(ctx, owner, refs, maxOpenGrants)
}

func (s *Service) prepareStored(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef, limit int) (UploadResponse, error) {
	return s.prepare(ctx, owner, "", refs, limit, func(ctx context.Context, ref media.FileRef) (bool, error) {
		rec, err := s.repo.GetFile(ctx, owner, ref.SHA256)
		if kernel.Is(err, kernel.KindNotFound) {
			return false, nil
		}
		if err != nil || rec.Size != ref.Size {
			return false, err
		}
		return s.hasBytes(ctx, ref.SHA256)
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
// or how big it is. (Posting a stored file still works once the session has
// uploaded its bytes, see Reuploaded, or if the agent can read a thread that
// has it: the library checks that when it posts.)
func (s *Service) PrepareAgentUpload(ctx context.Context, owner kernel.OwnerID, sessionID string, refs []media.FileRef) (UploadResponse, error) {
	return s.prepare(ctx, owner, sessionID, refs, maxOpenGrants, func(ctx context.Context, ref media.FileRef) (bool, error) {
		u, err := s.repo.FileUse(ctx, owner, ref.SHA256, sessionID)
		if err != nil || !u.Mine || !sizeMatches(ref.Size, u.Size) {
			return false, err
		}
		return s.hasBytes(ctx, ref.SHA256)
	})
}

// ConfirmAgent is Confirm for an agent's post. A file confirmed for the first
// time is recorded as this session's upload.
func (s *Service) ConfirmAgent(ctx context.Context, owner kernel.OwnerID, sessionID string, refs []media.FileRef) error {
	return s.confirm(ctx, owner, sessionID, refs, func(ctx context.Context, ref media.FileRef) error {
		return s.repo.RecordUpload(ctx, owner, ref.SHA256, sessionID, s.clock.Now())
	})
}

func (s *Service) prepare(ctx context.Context, owner kernel.OwnerID, sessionID string, refs []media.FileRef, limit int,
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
		// Refused before any upload link is signed, so the file's bytes never reach storage.
		if err := media.RefuseSecretFile(ref.Name); err != nil {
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
	if len(fresh) > 0 {
		// Until the grants are stored: calls at once must not all fit.
		defer s.quotaLocks.lock(string(owner))()
		if err := s.allowUploads(ctx, owner, limit, fresh, add); err != nil {
			return UploadResponse{}, err
		}
	}
	for _, ref := range fresh {
		up, err := s.grantUpload(ctx, owner, sessionID, ref, startWithin(add))
		if err != nil {
			return UploadResponse{}, err
		}
		out.Uploads = append(out.Uploads, up)
	}
	return out, nil
}

// startWithin is how long the links of files that go up together last, bytes in
// all: they may go up one after the other, and on a slow connection the last
// one starts only when the others are there. A link that ends during its own
// upload doesn't stop it.
func startWithin(bytes int64) time.Duration {
	return min(maxUploadTTL, UploadTTL+time.Duration(bytes/slowestUpload)*time.Second)
}

// storedNew reports whether the owner has ref's bytes, recording them if
// the owner uploaded them and this is the first time they are confirmed
// (created). Bytes stored for another account count only after a grant of this
// owner wrote them: the blob's upload proof must be that grant's id, at the
// size granted. For an agent it must be a grant of its own session. Knowing a
// hash, with or without a size, claims nothing.
func (s *Service) storedNew(ctx context.Context, owner kernel.OwnerID, sessionID string, ref media.FileRef, allow func(size int64) error) (ok, created bool, err error) {
	found, ok, err := s.storedRecord(ctx, owner, ref)
	if err != nil || found {
		return ok, false, err
	}
	grants, err := s.firstUseGrants(ctx, owner, sessionID, ref.SHA256)
	if err != nil {
		return false, false, err
	}
	if len(grants) == 0 {
		return s.storedAfterGrantGone(ctx, owner, ref)
	}
	defer s.dropper.Lock(ref.SHA256)()
	// Another confirm may have recorded this file while we waited for the
	// lock: then it is already stored and nothing new is charged.
	if found, ok, err := s.storedRecord(ctx, owner, ref); err != nil || found {
		return ok, false, err
	}
	grant, matched, err := s.uploadMatchesGrant(ctx, ref, grants, sessionID)
	if err != nil || !matched {
		return false, false, err
	}
	if err := s.dropSpare(ctx, grant); err != nil {
		return false, false, err
	}
	// Quota is checked again at the moment a record is committed, not only
	// when the upload was prepared: many prepared grants must not all confirm
	// past the limit, and a file already recorded costs nothing.
	if s.quota != nil {
		defer s.quotaLocks.lock(string(owner))()
		if err := allow(grant.Size); err != nil {
			return false, false, err
		}
	}
	ok, created, err = s.record(ctx, owner, ref, grant.Size)
	if err != nil || !created {
		return ok, created, err
	}
	if err := s.endGrant(ctx, owner, sessionID, ref, grant); err != nil {
		return false, false, err
	}
	return ok, created, nil
}

// storedRecord reports whether the owner already has ref, record and bytes,
// and whether its size matches ref (Size 0 matches any size).
func (s *Service) storedRecord(ctx context.Context, owner kernel.OwnerID, ref media.FileRef) (found, ok bool, err error) {
	rec, err := s.repo.GetFile(ctx, owner, ref.SHA256)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	if there, err := s.hasBytes(ctx, ref.SHA256); err != nil || !there {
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

// blobMatchesGrant finds the grant whose upload brought the stored blob, by the
// id the blob carries as its proof or by those the store kept beside it, if the
// blob has the size granted (and expected by ref).
func (s *Service) blobMatchesGrant(ctx context.Context, ref media.FileRef, grants []Grant) (Grant, bool, error) {
	size, uploadID, exists, err := s.blobs.UploadProof(ctx, ref.SHA256)
	if err != nil {
		return Grant{}, false, kernel.Unavailable("file storage is not reachable")
	}
	if !exists || uploadID == "" || !sizeMatches(ref.Size, size) {
		return Grant{}, false, nil
	}
	kept, _ := s.blobs.(ProofKeeper)
	for _, g := range grants {
		brought := g.UploadID == uploadID
		if !brought && kept != nil {
			if brought, err = kept.HasUpload(ctx, ref.SHA256, g.UploadID); err != nil {
				return Grant{}, false, kernel.Unavailable("file storage is not reachable")
			}
		}
		if brought {
			if g.Size != size {
				return g, false, nil
			}
			return g, true, s.dropper.Settled(ctx, ref.SHA256)
		}
	}
	return Grant{}, false, nil
}

// sizeMatches treats a want of zero as any size.
func sizeMatches(want, stored int64) bool {
	return want == 0 || want == stored
}

func (s *Service) record(ctx context.Context, owner kernel.OwnerID, ref media.FileRef, size int64) (ok, created bool, err error) {
	err = s.repo.SaveFile(ctx, s.newRecord(owner, ref, size))
	return err == nil, err == nil, err
}

func (s *Service) newRecord(owner kernel.OwnerID, ref media.FileRef, size int64) *Record {
	typ, name := ref.Type, ref.Name
	if typ == "" {
		typ = media.TypeOctetStream
	}
	if name == "" {
		name = ref.SHA256[:12]
	}
	return &Record{Owner: owner, SHA256: ref.SHA256, Size: size, Type: typ, Name: name, CreatedAt: s.clock.Now()}
}

// Confirm checks every file is stored. A ref with Size 0 matches any size
// (used for image previews, whose size the post does not carry).
func (s *Service) Confirm(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) error {
	return s.confirm(ctx, owner, "", refs, nil)
}

// ConfirmKept is Confirm for a file that nothing uses yet, such as one that is
// only looked at.
func (s *Service) ConfirmKept(ctx context.Context, owner kernel.OwnerID, ref media.FileRef) error {
	if err := checkRefs([]media.FileRef{ref}); err != nil {
		return err
	}
	ok, _, err := s.storedNew(ctx, owner, "", ref, func(size int64) error { return s.quota.AllowKept(ctx, owner, size) })
	if err == nil && !ok {
		err = NotUploaded(ref)
	}
	return err
}

// confirm checks every file is stored, calling first for each file
// confirmed for the first time. If a later file fails, earlier files stay
// recorded; the error says which ones so the caller knows what is already
// kept.
func (s *Service) confirm(ctx context.Context, owner kernel.OwnerID, sessionID string, refs []media.FileRef, first func(context.Context, media.FileRef) error) error {
	// The name a file is recorded under is the one given here, which need not be the one its upload was prepared with.
	if err := checkRefs(refs); err != nil {
		return err
	}
	if s.quota != nil {
		ctx = s.quota.OneChange(ctx)
	}
	var kept []string
	var before int64 // of those in kept
	for _, ref := range refs {
		var added int64
		ok, created, err := s.storedNew(ctx, owner, sessionID, ref, func(size int64) error {
			added = size
			return s.quota.AllowAfter(ctx, owner, before, size)
		})
		if err != nil {
			return withKeptHint(err, kept)
		}
		if !ok {
			return NotUploaded(ref)
		}
		if created {
			kept, before = append(kept, ref.Name), before+added
			if first != nil {
				if err := first(ctx, ref); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// NotUploaded is the error for a file whose bytes aren't stored, or not shown
// to be the caller's.
func NotUploaded(ref media.FileRef) error {
	err := kernel.Invalid("file %q (%s) is not uploaded", ref.Name, ref.SHA256[:12]).
		WithFix("upload it first: cadenza does this for you; retry the command").
		ForLog("a file (%s) is not uploaded", ref.SHA256[:12])
	err.Reason = kernel.ReasonNotUploaded
	return err
}

// checkRefs is the error for the first file whose hash is malformed or whose
// name says it holds secrets, before any file of the batch is recorded.
func checkRefs(refs []media.FileRef) error {
	for _, ref := range refs {
		if !media.ValidSHA256(ref.SHA256) {
			return kernel.Invalid("file %q has a bad sha256", ref.Name).WithFix("send the lowercase hex SHA-256 of the file")
		}
		if err := media.RefuseSecretFile(ref.Name); err != nil {
			return err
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
	hint := "already stored: " + strings.Join(names, ", ")
	if out.Fix == "" {
		out.Fix = hint
	} else {
		out.Fix += "; " + hint
	}
	return &out
}
