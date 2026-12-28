package files

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

type memRepo struct {
	sharp   map[kernel.OwnerID]bool
	mu      sync.Mutex
	recs    map[string]Record
	uploads map[string]bool // owner+sha+session
	grants  []grant
	pending map[string]bool // deletions storage has not confirmed
	named   map[string]bool // files that stored content names
	search  func() error    // runs in each search for named files
}

func (m *memRepo) FilesNamed(context.Context, []string) (map[string]bool, error) {
	if m.search != nil {
		if err := m.search(); err != nil {
			return nil, err
		}
	}
	return m.named, nil
}

func (m *memRepo) MarkDeletion(_ context.Context, sha string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pending == nil {
		m.pending = map[string]bool{}
	}
	m.pending[sha] = true
	return nil
}

func (m *memRepo) ClearDeletion(_ context.Context, sha string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.pending, sha)
	return nil
}

func (m *memRepo) DeletionPending(_ context.Context, sha string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pending[sha], nil
}

type grant struct {
	Grant
	key string // owner+sha
	at  time.Time
}

func (m *memRepo) GrantUpload(_ context.Context, owner kernel.OwnerID, sha string, g Grant, at, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.grants = append([]grant{{Grant: g, key: string(owner) + sha, at: at}}, m.grants...)
	return nil
}

func (m *memRepo) UploadGrants(_ context.Context, owner kernel.OwnerID, sha string, since time.Time) ([]Grant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Grant
	for _, g := range m.grants {
		if g.key == string(owner)+sha && !g.at.Before(since) {
			out = append(out, g.Grant)
		}
	}
	return out, nil
}

func (m *memRepo) UnfinishedBytes(_ context.Context, owner kernel.OwnerID, since time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sizes := map[string]int64{}
	for _, g := range m.grants {
		if _, stored := m.recs[g.key]; !stored && strings.HasPrefix(g.key, string(owner)) && !g.at.Before(since) {
			sizes[g.key] = max(sizes[g.key], g.Size)
		}
	}
	var n int64
	for _, size := range sizes {
		n += size
	}
	return n, nil
}

func (m *memRepo) GrantedBytes(_ context.Context, owner kernel.OwnerID, since time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for _, g := range m.grants {
		if strings.HasPrefix(g.key, string(owner)) && !g.at.Before(since) {
			n += g.Size
		}
	}
	return n, nil
}

func (m *memRepo) UploadGrantTime(_ context.Context, owner kernel.OwnerID, since time.Time, skip int) (time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, g := range m.grants { // newest first
		if !strings.HasPrefix(g.key, string(owner)) || g.at.Before(since) {
			continue
		}
		if skip == 0 {
			return g.at, nil
		}
		skip--
	}
	return time.Time{}, nil
}

func (m *memRepo) DropUploadGrants(context.Context, time.Time) (int64, error) { return 0, nil }

func (m *memRepo) ConsumeUploadGrant(_ context.Context, owner kernel.OwnerID, sha, uploadID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.grants = slices.DeleteFunc(m.grants, func(g grant) bool { return g.key == string(owner)+sha && g.UploadID == uploadID })
	return nil
}

func (m *memRepo) RecordUpload(_ context.Context, owner kernel.OwnerID, sha, session string, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.uploads == nil {
		m.uploads = map[string]bool{}
	}
	m.uploads[string(owner)+sha+session] = true
	return nil
}

func (m *memRepo) FileUse(_ context.Context, owner kernel.OwnerID, sha, session string) (Use, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.recs[string(owner)+sha]
	if !ok {
		return Use{}, nil
	}
	return Use{Stored: true, Size: r.Size, Mine: m.uploads[string(owner)+sha+session]}, nil
}

func (m *memRepo) CopyRecords(ctx context.Context, owner kernel.OwnerID, hashes []string) (map[string]CopyRecord, error) {
	out := map[string]CopyRecord{}
	for _, h := range hashes {
		if r, err := m.GetFile(ctx, owner, h); err == nil {
			pending, _ := m.DeletionPending(ctx, h)
			out[h] = CopyRecord{Record: *r, Pending: pending}
		}
	}
	return out, nil
}

func (m *memRepo) GetFile(_ context.Context, owner kernel.OwnerID, sha string) (*Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.recs[string(owner)+sha]
	if !ok {
		return nil, kernel.NotFound("no file")
	}
	return &r, nil
}

func (m *memRepo) SaveFile(_ context.Context, r *Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.recs == nil {
		m.recs = map[string]Record{}
	}
	if _, ok := m.recs[string(r.Owner)+r.SHA256]; !ok {
		m.recs[string(r.Owner)+r.SHA256] = *r
	}
	return nil
}

type fakeBlobs struct {
	objects    map[string]int64
	proofs     map[string]string
	lastUpload map[string]string
	fail       bool
	puts       int
	getTTL     time.Duration     // the lifetime of the last signed download
	anyHash    bool              // takes any bytes under a hash, like S3 without checksums
	data       map[string][]byte // bytes under a hash, when a test put them (putBytes)
	staged     map[string][]byte // bytes at an upload's spare key
	stagedFor  map[string]string // sha -> upload id of the latest upload signed to a spare key
	readBreaks bool              // reading a spare key back fails halfway
}

func (f *fakeBlobs) VerifiesHash() bool { return !f.anyHash }

func (f *fakeBlobs) PresignPut(_ context.Context, uploadID string, ref media.FileRef, ttl time.Duration) (Upload, error) {
	if f.fail {
		return Upload{}, errors.New("down")
	}
	f.puts++
	if f.lastUpload == nil {
		f.lastUpload = map[string]string{}
	}
	f.lastUpload[ref.SHA256] = uploadID
	delete(f.stagedFor, ref.SHA256)
	return Upload{SHA256: ref.SHA256, URL: "https://s3/" + ref.SHA256, Method: "PUT"}, nil
}

func (f *fakeBlobs) PresignStagedPut(_ context.Context, uploadID string, ref media.FileRef, _ time.Duration) (Upload, error) {
	f.puts++
	if f.stagedFor == nil {
		f.stagedFor = map[string]string{}
	}
	f.stagedFor[ref.SHA256] = uploadID
	return Upload{SHA256: ref.SHA256, URL: "https://s3/" + ref.SHA256, Method: "PUT"}, nil
}

func (f *fakeBlobs) ReadBlob(_ context.Context, sha string) (io.ReadCloser, error) {
	b, ok := f.data[sha]
	if !ok {
		return nil, kernel.NotFound("not stored")
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

func (f *fakeBlobs) ReadStaged(_ context.Context, uploadID string) (io.ReadCloser, error) {
	b, ok := f.staged[uploadID]
	if !ok {
		return nil, kernel.NotFound("not stored")
	}
	if f.readBreaks {
		return io.NopCloser(io.MultiReader(bytes.NewReader(b[:len(b)/2]), iotest.ErrReader(errors.New("connection reset")))), nil
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

func (f *fakeBlobs) DeleteStaged(_ context.Context, uploadID string) error {
	delete(f.staged, uploadID)
	return nil
}

// putBytes simulates a client PUT of b through the latest upload signed for
// sha, to the spare key when that is where it was signed.
func (f *fakeBlobs) putBytes(sha string, b []byte) {
	if id, ok := f.stagedFor[sha]; ok {
		if f.staged == nil {
			f.staged = map[string][]byte{}
		}
		f.staged[id] = b
		return
	}
	f.put(sha, int64(len(b)))
	if f.data == nil {
		f.data = map[string][]byte{}
	}
	f.data[sha] = b
}

func (f *fakeBlobs) PresignGet(_ context.Context, sha, typ, name string, ttl time.Duration) (FileURL, error) {
	f.getTTL = ttl
	if f.fail {
		return FileURL{}, errors.New("down")
	}
	return FileURL{URL: "https://s3/" + sha + "?type=" + typ + "&name=" + name}, nil
}

func (f *fakeBlobs) Stat(_ context.Context, sha string) (int64, bool, error) {
	if f.fail {
		return 0, false, errors.New("down")
	}
	n, ok := f.objects[sha]
	return n, ok, nil
}

func (f *fakeBlobs) UploadProof(_ context.Context, sha string) (int64, string, bool, error) {
	if f.fail {
		return 0, "", false, errors.New("down")
	}
	n, ok := f.objects[sha]
	if !ok {
		return 0, "", false, nil
	}
	return n, f.proofs[sha], true, nil
}

func (f *fakeBlobs) put(sha string, size int64) {
	if f.objects == nil {
		f.objects = map[string]int64{}
	}
	if f.proofs == nil {
		f.proofs = map[string]string{}
	}
	f.objects[sha] = size
	f.proofs[sha] = f.lastUpload[sha]
}

const (
	shaA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	shaB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func newSvc() (*Service, *memRepo, *fakeBlobs) {
	r := &memRepo{recs: map[string]Record{}}
	b := &fakeBlobs{objects: map[string]int64{}}
	return NewService(r, b, kernel.NewFakeClock(time.Now())), r, b
}

// uploadAs asks for an upload of r as owner and puts its bytes, as the
// apps do before posting.
func uploadAs(t *testing.T, s *Service, blobs *fakeBlobs, owner kernel.OwnerID, r media.FileRef) {
	t.Helper()
	if _, err := s.PrepareUpload(context.Background(), owner, []media.FileRef{r}); err != nil {
		t.Fatal(err)
	}
	blobs.put(r.SHA256, r.Size)
}

func ref(sha string, size int64) media.FileRef {
	return media.FileRef{SHA256: sha, Size: size, Type: media.TypeWebP, Name: "a.webp"}
}

func TestPrepareUploadOnlySignsFilesTheOwnerHasNot(t *testing.T) {
	s, repo, blobs := newSvc()
	ctx := context.Background()
	uploadAs(t, s, blobs, "o_1", ref(shaA, 10))
	if err := s.Confirm(ctx, "o_1", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatal(err)
	}
	out, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{ref(shaA, 10), ref(shaB, 20), ref(shaB, 20)})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Existing) != 1 || out.Existing[0] != shaA || len(out.Uploads) != 1 || out.Uploads[0].SHA256 != shaB {
		t.Fatalf("unexpected %+v", out)
	}
	// Bytes in the bucket for another account are uploaded again, and
	// asking records nothing.
	out, _ = s.PrepareUpload(ctx, "o_2", []media.FileRef{ref(shaA, 10)})
	if len(out.Existing) != 0 || len(out.Uploads) != 1 {
		t.Fatalf("another owner's stored file must look new: %+v", out)
	}
	if _, err := repo.GetFile(ctx, "o_2", shaA); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal("asking for an upload recorded the file")
	}
	// A size mismatch means the object is not the one described: upload again.
	out, _ = s.PrepareUpload(ctx, "o_1", []media.FileRef{ref(shaA, 11)})
	if len(out.Uploads) != 1 {
		t.Fatal("size mismatch must require an upload")
	}
}

// expectUnclaimed checks that owner cannot confirm ref by a person's or an
// agent's path or download it.
func expectUnclaimed(t *testing.T, s *Service, owner kernel.OwnerID, r media.FileRef) {
	t.Helper()
	if err := s.Confirm(context.Background(), owner, []media.FileRef{r}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("size %d claimed without an upload: %v", r.Size, err)
	}
	if err := s.ConfirmAgent(context.Background(), owner, "s_1", []media.FileRef{r}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("an agent claimed size %d without an upload: %v", r.Size, err)
	}
	if _, err := s.DownloadURL(context.Background(), owner, r.SHA256, ""); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal("a download was signed without an upload")
	}
}

// Knowing a hash, with or without a size, gets no one another account's
// file: confirming it needs bytes written through this owner's own grant,
// at the size stored, not long ago. Asking for a grant and never PUTting
// claims nothing even though the blob is already stored.
func TestNoClaimByHash(t *testing.T) {
	s, repo, blobs := newSvc()
	ctx := context.Background()
	uploadAs(t, s, blobs, "o_owner", ref(shaA, 10))
	if err := s.Confirm(ctx, "o_owner", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatal(err)
	}
	ownerProof := blobs.proofs[shaA]
	if ownerProof == "" {
		t.Fatal("the owner's upload left no proof")
	}
	expectUnclaimed(t, s, "o_thief", ref(shaA, 10))
	expectUnclaimed(t, s, "o_thief", media.FileRef{SHA256: shaA, Type: media.TypeWebP})
	// A grant at the stored size, with no PUT through it, does not claim the
	// owner's bytes: the blob's proof is still the owner's grant.
	if _, err := s.PrepareUpload(ctx, "o_thief", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatal(err)
	}
	if blobs.proofs[shaA] != ownerProof {
		t.Fatal("only a PUT writes the blob's proof")
	}
	expectUnclaimed(t, s, "o_thief", ref(shaA, 10))
	// An upload handed out at another size does not match the stored bytes.
	if _, err := s.PrepareUpload(ctx, "o_thief", []media.FileRef{ref(shaA, 11)}); err != nil {
		t.Fatal(err)
	}
	expectUnclaimed(t, s, "o_thief", media.FileRef{SHA256: shaA, Type: media.TypeWebP})
	// Uploading the bytes through this owner's grant at the stored size does.
	if _, err := s.PrepareUpload(ctx, "o_thief", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatal(err)
	}
	blobs.put(shaA, 10)
	if err := s.Confirm(ctx, "o_thief", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatalf("after uploading the bytes: %v", err)
	}
	if left, _ := repo.UploadGrants(ctx, "o_thief", shaA, time.Time{}); slices.ContainsFunc(left, func(g Grant) bool { return g.UploadID == blobs.proofs[shaA] }) {
		t.Fatalf("the grant was not consumed: %+v", left)
	}
	if _, err := s.DownloadURL(ctx, "o_thief", shaA, ""); err != nil {
		t.Fatalf("owner of the file can't download it: %v", err)
	}
}

// A blob the server wrote itself (no upload proof) is not claimed by an
// upload grant: the bytes must have come through a granted PUT.
func TestClaimNeedsStoredProof(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	blobs.objects[shaA] = 10 // stored without a proof
	if _, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(ctx, "o_1", []media.FileRef{ref(shaA, 10)}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a blob with no upload proof was claimed: %v", err)
	}
	blobs.put(shaA, 10)
	if err := s.Confirm(ctx, "o_1", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatalf("after a PUT through the grant: %v", err)
	}
}

// Two owners uploading the same bytes through their own grants both get a
// record; the last PUT's proof wins and the other's earlier record stays.
func TestTwoOwnersUploadSameBytes(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	uploadAs(t, s, blobs, "o_alice", ref(shaA, 10))
	if err := s.Confirm(ctx, "o_alice", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PrepareUpload(ctx, "o_bob", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(ctx, "o_bob", []media.FileRef{ref(shaA, 10)}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("bob claimed before uploading: %v", err)
	}
	blobs.put(shaA, 10)
	if err := s.Confirm(ctx, "o_bob", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatalf("bob after uploading: %v", err)
	}
	for _, owner := range []kernel.OwnerID{"o_alice", "o_bob"} {
		if _, err := s.DownloadURL(ctx, owner, shaA, ""); err != nil {
			t.Fatalf("%s can't download after both uploaded: %v", owner, err)
		}
	}
	out, err := s.PrepareUpload(ctx, "o_alice", []media.FileRef{ref(shaA, 10)})
	if err != nil || len(out.Existing) != 1 || len(out.Uploads) != 0 {
		t.Fatalf("alice's own file must need no upload: %+v %v", out, err)
	}
}

// Concurrently confirming the same upload by one owner records one row and
// consumes the grant.
func TestConcurrentConfirmConsumesOnce(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	uploadAs(t, s, blobs, "o_1", ref(shaA, 10))
	errs := make(chan error, 2)
	for range 2 {
		go func() { errs <- s.Confirm(ctx, "o_1", []media.FileRef{ref(shaA, 10)}) }()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent confirm: %v", err)
		}
	}
	if _, err := s.DownloadURL(ctx, "o_1", shaA, ""); err != nil {
		t.Fatalf("download after concurrent confirm: %v", err)
	}
}

type quotaRepo struct {
	repo *memRepo
	max  int64
}

func (q *quotaRepo) AllowBytes(_ context.Context, owner kernel.OwnerID, add int64) error {
	q.repo.mu.Lock()
	defer q.repo.mu.Unlock()
	var n int64
	for _, r := range q.repo.recs {
		if r.Owner == owner {
			n += r.Size
		}
	}
	if n+add > q.max {
		return kernel.Forbidden("this account has reached its storage limit")
	}
	return nil
}

func (q *quotaRepo) StorageLimit(kernel.OwnerID) int64 { return q.max }

// Preparing several uploads that each fit the quota must not let all of
// them confirm: bytes are charged when a file is first recorded.
func TestQuotaIsCheckedAgainWhenConfirming(t *testing.T) {
	s, repo, blobs := newSvc()
	ctx := context.Background()
	q := &quotaRepo{repo: repo, max: 1 << 20}
	s.UseQuota(q)
	refs := make([]media.FileRef, 5)
	for i := range refs {
		refs[i] = ref(strings.Repeat("abcdef"[i:i+1], 64), 1<<20)
		if _, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{refs[i]}); err != nil {
			t.Fatalf("prepare %d: %v", i, err)
		}
		blobs.put(refs[i].SHA256, refs[i].Size)
	}
	if err := s.Confirm(ctx, "o_1", []media.FileRef{refs[0]}); err != nil {
		t.Fatal(err)
	}
	for i, r := range refs[1:] {
		if err := s.Confirm(ctx, "o_1", []media.FileRef{r}); !kernel.Is(err, kernel.KindForbidden) {
			t.Fatalf("confirm %d over quota: %v", i+1, err)
		}
	}
	if _, err := repo.GetFile(ctx, "o_1", refs[1].SHA256); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("an over-quota file was recorded: %v", err)
	}
	if err := s.Confirm(ctx, "o_1", []media.FileRef{refs[0]}); err != nil {
		t.Fatalf("re-confirming a recorded file must not charge it again: %v", err)
	}
}

// A multi-file confirm that fails over quota halfway says which earlier
// files were kept, and keeps only those.
func TestConfirmOverQuotaNamesAlreadyStoredFiles(t *testing.T) {
	s, repo, blobs := newSvc()
	ctx := context.Background()
	s.UseQuota(&quotaRepo{repo: repo, max: 1 << 20})
	first := ref(shaA, 600<<10)
	first.Name = "first.bin"
	second := ref(shaB, 600<<10)
	second.Name = "second.bin"
	for _, r := range []media.FileRef{first, second} {
		if _, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{r}); err != nil {
			t.Fatal(err)
		}
		blobs.put(r.SHA256, r.Size)
	}
	err := s.Confirm(ctx, "o_1", []media.FileRef{first, second})
	if !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("confirm over quota: %v", err)
	}
	var ke *kernel.Error
	if !errors.As(err, &ke) || !strings.Contains(ke.Fix, `"first.bin"`) || strings.Contains(ke.Fix, `"second.bin"`) {
		t.Fatalf("the error must name the kept file: %+v", err)
	}
	if _, err := repo.GetFile(ctx, "o_1", shaA); err != nil {
		t.Fatalf("the first file must be kept: %v", err)
	}
	if _, err := repo.GetFile(ctx, "o_1", shaB); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the second file must not be kept: %v", err)
	}
}

func TestUploadGrantExpires(t *testing.T) {
	clock := kernel.NewFakeClock(time.Now())
	blobs := &fakeBlobs{objects: map[string]int64{}}
	s := NewService(&memRepo{recs: map[string]Record{}}, blobs, clock)
	uploadAs(t, s, blobs, "o_1", ref(shaA, 10))
	clock.Advance(UploadGrantTTL + time.Minute)
	if err := s.Confirm(context.Background(), "o_1", []media.FileRef{ref(shaA, 10)}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("an old grant still counts: %v", err)
	}
}

// Files the server wrote itself (an export, a .cadenza file's contents) are
// adopted without an upload, if stored at their size.
func TestAdopt(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	if err := s.Adopt(ctx, "o_1", []media.FileRef{ref(shaA, 10)}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("nothing stored: %v", err)
	}
	blobs.objects[shaA] = 10
	if err := s.Adopt(ctx, "o_1", []media.FileRef{ref(shaA, 11)}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("wrong size: %v", err)
	}
	if err := s.Adopt(ctx, "o_1", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(ctx, "o_1", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareUploadErrors(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	if _, err := s.PrepareUpload(ctx, "o_1", nil); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("empty list accepted")
	}
	if _, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{{SHA256: "x"}}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("invalid ref accepted")
	}
	blobs.fail = true
	if _, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{ref(shaA, 1)}); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("storage down should be unavailable, got %v", err)
	}
}

// A secrets file is refused by its name before an upload link is signed, for
// the owner and for an agent, even when the same bytes are already stored.
func TestPrepareUploadRefusesSecretNames(t *testing.T) {
	s, repo, blobs := newSvc()
	ctx := context.Background()
	uploadAs(t, s, blobs, "o_1", ref(shaB, 5))
	for _, name := range []string{".env", "prod.env", "server.pem", "id_rsa", ".ENV"} {
		plain, secret, stored := ref(shaA, 3), ref(strings.Repeat("c", 64), 4), ref(shaB, 5)
		secret.Name, stored.Name = name, name
		for _, refs := range [][]media.FileRef{{plain, secret}, {stored}} {
			_, err := s.PrepareUpload(ctx, "o_1", refs)
			if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), "looks like a secrets file") {
				t.Fatalf("%q: owner upload not refused: %v", name, err)
			}
			if _, err := s.PrepareAgentUpload(ctx, "o_1", "s_1", refs); !kernel.Is(err, kernel.KindInvalid) {
				t.Fatalf("%q: agent upload not refused: %v", name, err)
			}
		}
	}
	if len(repo.grants) != 1 {
		t.Fatalf("a refused batch must sign no upload: %d grants", len(repo.grants))
	}
	plain := ref(shaA, 3)
	plain.Name = ".env.example"
	if _, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{plain}); err != nil {
		t.Fatalf("an example file is not a secret: %v", err)
	}
}

// A file prepared under a harmless name is not recorded under a secret one:
// the name given when it is recorded is checked too, for the owner, an agent
// and a file the server wrote itself, and no file of the batch is recorded.
func TestRecordingRefusesSecretNames(t *testing.T) {
	s, repo, blobs := newSvc()
	ctx := context.Background()
	plain, renamed := ref(shaA, 3), ref(shaB, 5)
	uploadAs(t, s, blobs, "o_1", plain)
	uploadAs(t, s, blobs, "o_1", renamed)
	for _, name := range []string{".env", "id_rsa", "server.pem", ".env\u00a0."} {
		renamed.Name = name
		refs := []media.FileRef{plain, renamed}
		for how, err := range map[string]error{
			"owner": s.Confirm(ctx, "o_1", refs),
			"agent": s.ConfirmAgent(ctx, "o_1", "s_1", refs),
			"adopt": s.Adopt(ctx, "o_1", refs),
		} {
			if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), "looks like a secrets file") {
				t.Fatalf("%q by %s: not refused: %v", name, how, err)
			}
		}
	}
	if len(repo.recs) != 0 {
		t.Fatalf("a refused batch records no file: %+v", repo.recs)
	}
	renamed.Name = "notes.webp"
	if err := s.Confirm(ctx, "o_1", []media.FileRef{plain, renamed}); err != nil || len(repo.recs) != 2 {
		t.Fatalf("plain names are recorded: %v, %d records", err, len(repo.recs))
	}
}

func TestConfirm(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	err := s.Confirm(ctx, "o_1", []media.FileRef{ref(shaA, 10)})
	if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), "not uploaded") {
		t.Fatalf("missing file: %v", err)
	}
	uploadAs(t, s, blobs, "o_1", ref(shaA, 10))
	if err := s.Confirm(ctx, "o_1", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatal(err)
	}
	// Previews are confirmed with size 0.
	uploadAs(t, s, blobs, "o_1", ref(shaB, 5))
	if err := s.Confirm(ctx, "o_1", []media.FileRef{{SHA256: shaB, Type: media.TypeWebP}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(ctx, "o_1", nil); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmCopyChecksPendingDeletesAndSizes(t *testing.T) {
	ctx := t.Context()
	s, repo, blobs := newSvc()
	refs := []media.FileRef{ref(shaA, 10)}
	uploadAs(t, s, blobs, "o_1", refs[0])
	if _, err := s.ConfirmCopy(ctx, "o_1", refs); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmCopy(ctx, "o_1", []media.FileRef{ref(shaA, 11)}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("size mismatch: %v", err)
	}
	if err := repo.MarkDeletion(ctx, shaA); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmCopy(ctx, "o_1", refs); err != nil {
		t.Fatal(err)
	}
	if err := blobs.Delete(ctx, shaA); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmCopy(ctx, "o_1", refs); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("missing bytes: %v", err)
	}
}

func TestDownloadURL(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	if _, err := s.DownloadURL(ctx, "o_1", "nope", ""); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("bad sha accepted")
	}
	if _, err := s.DownloadURL(ctx, "o_1", shaA, ""); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal("unknown file signed")
	}
	uploadAs(t, s, blobs, "o_1", ref(shaA, 10))
	if err := s.Confirm(ctx, "o_1", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatal(err)
	}
	u, err := s.DownloadURL(ctx, "o_1", shaA, "")
	if err != nil || !strings.Contains(u.URL, "type=image/webp") || !strings.Contains(u.URL, "name=a.webp") {
		t.Fatalf("DownloadURL = %v, %v", u, err)
	}
	if u, err := s.DownloadURL(ctx, "o_1", shaA, "report.webp"); err != nil || !strings.Contains(u.URL, "name=report.webp") {
		t.Fatalf("a link downloads under the name asked for: %v, %v", u, err)
	}
	if blobs.getTTL > 5*time.Minute || blobs.getTTL <= 0 {
		t.Fatalf("download links live %v; at most 5 minutes (R20)", blobs.getTTL)
	}
	if _, err := s.DownloadURL(ctx, "o_2", shaA, ""); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal("another owner's file signed")
	}
	blobs.fail = true
	if _, err := s.DownloadURL(ctx, "o_1", shaA, ""); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatal("storage down should be unavailable")
	}
}

func (f *fakeBlobs) Delete(_ context.Context, sha string) error {
	if f.fail {
		return errors.New("down")
	}
	delete(f.objects, sha)
	delete(f.proofs, sha)
	delete(f.data, sha)
	return nil
}

func (m *memRepo) FileHolders(_ context.Context, sha string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, r := range m.recs {
		if r.SHA256 == sha {
			n++
		}
	}
	return n, nil
}

func TestRowURL(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	if _, err := s.RowURL(ctx, media.FileRef{SHA256: "nope"}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("bad sha accepted")
	}
	u, err := s.RowURL(ctx, ref(shaA, 10))
	if err != nil || !strings.Contains(u.URL, "type=image/webp") || !strings.Contains(u.URL, "name=a.webp") {
		t.Fatalf("RowURL = %v, %v", u, err)
	}
	blobs.fail = true
	if _, err := s.RowURL(ctx, ref(shaA, 10)); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatal("storage down should be unavailable")
	}
}

// A malformed hash, which a copy from another server may carry, is refused
// before anything looks at the file; it must never panic.
func TestMalformedHashesAreRefused(t *testing.T) {
	s, _, _ := newSvc()
	ctx := context.Background()
	for _, sha := range []string{"", "abc123", strings.Repeat("Z", 64)} {
		refs := []media.FileRef{{SHA256: sha, Size: 1, Type: media.TypePDF, Name: "a.pdf"}}
		for what, err := range map[string]error{"confirm": s.Confirm(ctx, "o_1", refs), "adopt": s.Adopt(ctx, "o_1", refs)} {
			if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), "bad sha256") {
				t.Errorf("%s %q: %v", what, sha, err)
			}
		}
	}
}

func TestReadGivesOnlyTheOwnersFileUpToTheLimit(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	uploadAs(t, s, blobs, "o_1", ref(shaA, 4))
	if err := s.Confirm(ctx, "o_1", []media.FileRef{ref(shaA, 4)}); err != nil {
		t.Fatal(err)
	}
	blobs.data = map[string][]byte{shaA: []byte("webp")}
	if raw, err := s.Read(ctx, "o_1", shaA, 4); err != nil || string(raw) != "webp" {
		t.Errorf("Read = %q, %v", raw, err)
	}
	for name, c := range map[string]struct {
		owner kernel.OwnerID
		sha   string
		limit int64
		kind  kernel.Kind
	}{
		"a bad sha256":      {"o_1", "nope", 4, kernel.KindInvalid},
		"over the limit":    {"o_1", shaA, 3, kernel.KindInvalid},
		"of another person": {"o_2", shaA, 4, kernel.KindNotFound},
	} {
		if raw, err := s.Read(ctx, c.owner, c.sha, c.limit); !kernel.Is(err, c.kind) || raw != nil {
			t.Errorf("%s: %q, %v", name, raw, err)
		}
	}
}

// Uploads that are started and never finished fill the storage without
// counting to the account's limit, so they have a limit of their own. Asking
// for the same file again costs nothing, and neither does a finished upload.
func TestUploadsNeverFinishedAreLimited(t *testing.T) {
	clock := kernel.NewFakeClock(time.Now())
	repo, blobs := &memRepo{recs: map[string]Record{}}, &fakeBlobs{objects: map[string]int64{}}
	s := NewService(repo, blobs, clock)
	ctx := context.Background()
	const mb = 1 << 20
	s.UseQuota(&quotaRepo{repo: repo, max: 500 * mb})
	video := func(i int) media.FileRef {
		return media.FileRef{SHA256: strings.Repeat("abcdef"[i:i+1], 64), Size: 500 * mb, Type: "video/mp4", Name: "v.mp4"}
	}
	ask := func(i int) error {
		_, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{video(i)})
		return err
	}
	for i := range 3 { // 1500 of the 500 MB and the gigabyte beside it
		if err := ask(i); err != nil {
			t.Fatalf("upload %d: %v", i, err)
		}
	}
	err := ask(3)
	if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "never finished") {
		t.Fatalf("a fourth unfinished upload: %v", err)
	}
	if err := ask(0); err != nil {
		t.Fatalf("the same file again: %v", err)
	}
	if _, err := s.PrepareUpload(ctx, "o_2", []media.FileRef{video(3)}); err != nil {
		t.Fatalf("another account: %v", err)
	}
	clock.Advance(UploadGrantTTL + time.Second)
	if err := ask(3); err != nil {
		t.Fatalf("a day later: %v", err)
	}
}

func (f *fakeBlobs) WriteBlob(_ context.Context, sha string, size int64, r io.Reader) error {
	b, err := io.ReadAll(r)
	if err != nil {
		// As the S3 store does: it can't tell bytes it failed to read from a damaged file.
		return kernel.Invalid("the file is damaged or cannot be read")
	}
	if int64(len(b)) != size || hashOf(b) != sha {
		return kernel.Invalid("wrong file hash")
	}
	if f.data == nil {
		f.data = map[string][]byte{}
	}
	f.data[sha], f.objects[sha] = b, size
	delete(f.proofs, sha)
	return nil
}
