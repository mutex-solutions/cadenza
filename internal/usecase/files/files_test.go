package files

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

type memRepo struct {
	recs    map[string]Record
	uploads map[string]bool // owner+sha+session
	grants  map[string]grant
}

type grant struct {
	size int64
	at   time.Time
}

func (m *memRepo) GrantUpload(_ context.Context, owner kernel.OwnerID, sha string, size int64, at, _ time.Time) error {
	if m.grants == nil {
		m.grants = map[string]grant{}
	}
	m.grants[string(owner)+sha] = grant{size: size, at: at}
	return nil
}

func (m *memRepo) UploadGrant(_ context.Context, owner kernel.OwnerID, sha string, since time.Time) (int64, error) {
	g, ok := m.grants[string(owner)+sha]
	if !ok || g.at.Before(since) {
		return 0, kernel.NotFound("no upload grant")
	}
	return g.size, nil
}

func (m *memRepo) RecordUpload(_ context.Context, owner kernel.OwnerID, sha, session string, _ time.Time) error {
	if m.uploads == nil {
		m.uploads = map[string]bool{}
	}
	m.uploads[string(owner)+sha+session] = true
	return nil
}

func (m *memRepo) FileUse(_ context.Context, owner kernel.OwnerID, sha, session string) (Use, error) {
	r, ok := m.recs[string(owner)+sha]
	if !ok {
		return Use{}, nil
	}
	return Use{Stored: true, Size: r.Size, Mine: m.uploads[string(owner)+sha+session]}, nil
}

func (m *memRepo) GetFile(_ context.Context, owner kernel.OwnerID, sha string) (*Record, error) {
	r, ok := m.recs[string(owner)+sha]
	if !ok {
		return nil, kernel.NotFound("no file")
	}
	return &r, nil
}

func (m *memRepo) SaveFile(_ context.Context, r *Record) error {
	if _, ok := m.recs[string(r.Owner)+r.SHA256]; !ok {
		m.recs[string(r.Owner)+r.SHA256] = *r
	}
	return nil
}

type fakeBlobs struct {
	objects map[string]int64
	fail    bool
	puts    int
	getTTL  time.Duration // the lifetime of the last signed download
	anyHash bool          // takes any bytes under a hash, like S3 without checksums
}

func (f *fakeBlobs) VerifiesHash() bool { return !f.anyHash }

func (f *fakeBlobs) PresignPut(_ context.Context, ref media.FileRef, ttl time.Duration) (Upload, error) {
	if f.fail {
		return Upload{}, errors.New("down")
	}
	f.puts++
	return Upload{SHA256: ref.SHA256, URL: "https://s3/" + ref.SHA256, Method: "PUT"}, nil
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
	blobs.objects[r.SHA256] = r.Size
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

// Knowing a hash, with or without a size, gets no one another account's
// file: confirming it needs an upload this owner was handed, at the size
// stored, not long ago.
func TestNoClaimByHash(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	uploadAs(t, s, blobs, "o_owner", ref(shaA, 10))
	for _, r := range []media.FileRef{ref(shaA, 10), {SHA256: shaA, Type: media.TypeWebP}} {
		if err := s.Confirm(ctx, "o_thief", []media.FileRef{r}); !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("size %d claimed without an upload: %v", r.Size, err)
		}
		if err := s.ConfirmAgent(ctx, "o_thief", "s_1", []media.FileRef{r}); !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("an agent claimed size %d without an upload: %v", r.Size, err)
		}
	}
	if _, err := s.DownloadURL(ctx, "o_thief", shaA); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal("the hash alone signed a download")
	}
	// An upload handed out at another size does not match the stored bytes.
	if _, err := s.PrepareUpload(ctx, "o_thief", []media.FileRef{ref(shaA, 11)}); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(ctx, "o_thief", []media.FileRef{{SHA256: shaA, Type: media.TypeWebP}}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a preview with no size claimed a grant at the wrong size: %v", err)
	}
	// An upload at the stored size, checked by the store, does.
	if _, err := s.PrepareUpload(ctx, "o_thief", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(ctx, "o_thief", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatalf("after uploading the bytes: %v", err)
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

func TestDownloadURL(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	if _, err := s.DownloadURL(ctx, "o_1", "nope"); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("bad sha accepted")
	}
	if _, err := s.DownloadURL(ctx, "o_1", shaA); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal("unknown file signed")
	}
	uploadAs(t, s, blobs, "o_1", ref(shaA, 10))
	if err := s.Confirm(ctx, "o_1", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatal(err)
	}
	u, err := s.DownloadURL(ctx, "o_1", shaA)
	if err != nil || !strings.Contains(u.URL, "type=image/webp") || !strings.Contains(u.URL, "name=a.webp") {
		t.Fatalf("DownloadURL = %v, %v", u, err)
	}
	if blobs.getTTL > 5*time.Minute || blobs.getTTL <= 0 {
		t.Fatalf("download links live %v; at most 5 minutes (R20)", blobs.getTTL)
	}
	if _, err := s.DownloadURL(ctx, "o_2", shaA); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal("another owner's file signed")
	}
	blobs.fail = true
	if _, err := s.DownloadURL(ctx, "o_1", shaA); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatal("storage down should be unavailable")
	}
}

func (f *fakeBlobs) Delete(_ context.Context, sha string) error {
	if f.fail {
		return errors.New("down")
	}
	delete(f.objects, sha)
	return nil
}

func (m *memRepo) FileHolders(_ context.Context, sha string) (int, error) {
	n := 0
	for _, r := range m.recs {
		if r.SHA256 == sha {
			n++
		}
	}
	return n, nil
}
