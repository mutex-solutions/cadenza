package fileshare_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// incompressible makes data that the export ZIP cannot shrink much.
func incompressible(n int) []byte {
	b := make([]byte, n)
	seed := []byte{1, 2, 3}
	for i := 0; i < n; i += 32 {
		sum := sha256.Sum256(append(seed, byte(i/32)))
		copy(b[i:], sum[:])
		seed = sum[:]
	}
	return b
}

// sharedServer is a Public server whose file sharing knows the accounts'
// quotas, as the real one does.
func sharedServer(t *testing.T) *side {
	s := newSide(t, 7)
	s.share = s.FileShare
	s.Public(t)
	return s
}

func uploadAs(t *testing.T, s *side, who kernel.OwnerID, name, typ string, data []byte) media.FileRef {
	t.Helper()
	sum := sha256.Sum256(data)
	ref := media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Type: typ, Name: name}
	if _, err := s.Files.PrepareUpload(ctx, who, []media.FileRef{ref}); err != nil {
		t.Fatal(err)
	}
	s.Blobs.Put(ref.SHA256, data)
	return ref
}

func TestOpeningAFileCountsAgainstTheQuota(t *testing.T) {
	alex, mai := newSide(t, 1), sharedServer(t)
	big := alex.Upload("data.bin", media.TypeOctetStream, bytes.Repeat([]byte{7}, 2<<20))
	up, err := alex.Library.Upload(ctx, alex.owner, library.UploadArtifactInput{Title: "Data", Files: []media.FileRef{big}})
	if err != nil {
		t.Fatal(err)
	}
	ex, err := alex.share.Export(ctx, alex.owner, up.ArtifactID, fileshare.ExportFileInput{SenderName: "Alex"})
	if err != nil {
		t.Fatal(err)
	}
	file, _ := alex.Blobs.Get(ex.File.SHA256)
	bob, _ := mai.Member(t, "bob@example.com", "member")
	ref := uploadAs(t, mai, bob, "in.cadenza", media.TypeOctetStream, file)
	if err := mai.Accounts.SetQuota(ctx, mai.owner, bob, account.QuotaInput{MaxBytes: 1 << 20}); err != nil {
		t.Fatal(err)
	}
	_, err = mai.share.Open(ctx, bob, fileshare.OpenFileInput{File: ref, Accept: true})
	if !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("a small file unpacking past the quota opens: %v", err)
	}
	if _, ok := mai.Blobs.Get(big.SHA256); ok {
		t.Fatal("refused, its contents are not stored")
	}
	if err := mai.Accounts.SetQuota(ctx, mai.owner, bob, account.QuotaInput{MaxBytes: 10 << 20}); err != nil {
		t.Fatal(err)
	}
	if _, err := mai.share.Open(ctx, bob, fileshare.OpenFileInput{File: ref, Accept: true}); err != nil {
		t.Fatal(err)
	}
	once := used(t, mai, bob)
	if once < 2<<20 {
		t.Fatalf("the opened files count as the owner's: %d bytes", once)
	}
	// Opening it again takes only the text, not another copy of data.bin.
	text := once - big.Size
	if err := mai.Accounts.SetQuota(ctx, mai.owner, bob, account.QuotaInput{MaxBytes: once + text}); err != nil {
		t.Fatal(err)
	}
	if _, err := mai.share.Open(ctx, bob, fileshare.OpenFileInput{File: ref, Accept: true}); err != nil {
		t.Fatalf("reopening with room for the text: %v", err)
	}
	if got := used(t, mai, bob); got != once+text {
		t.Fatalf("second open: %d bytes, want %d", got, once+text)
	}
}

// An export is stored as one of the owner's files that nothing uses: it takes
// no room of the others and is held to a limit of its own, as large.
func TestExportsHaveALimitOfTheirOwn(t *testing.T) {
	s := sharedServer(t)
	bob, _ := s.Member(t, "bob@example.com", account.RoleMember)
	big := uploadAs(t, s, bob, "data.bin", media.TypeOctetStream, incompressible(2<<20))
	up, err := s.Library.Upload(ctx, bob, library.UploadArtifactInput{Title: "Data", Files: []media.FileRef{big}})
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.Accounts.Usage(ctx, bob)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Accounts.SetQuota(ctx, s.owner, bob, account.QuotaInput{MaxBytes: 1 << 20}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.share.Export(ctx, bob, up.ArtifactID, fileshare.ExportFileInput{}); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("export over the quota: %v", err)
	}
	afterBlocked, err := s.Accounts.Usage(ctx, bob)
	if err != nil {
		t.Fatal(err)
	}
	if afterBlocked.Bytes != before.Bytes {
		t.Fatalf("a refused export stored bytes: %d -> %d", before.Bytes, afterBlocked.Bytes)
	}
	if err := s.Accounts.SetQuota(ctx, s.owner, bob, account.QuotaInput{MaxBytes: 10 << 20}); err != nil {
		t.Fatal(err)
	}
	out, err := s.share.Export(ctx, bob, up.ArtifactID, fileshare.ExportFileInput{})
	if err != nil {
		t.Fatal(err)
	}
	afterAllowed, err := s.Accounts.Usage(ctx, bob)
	if err != nil {
		t.Fatal(err)
	}
	if afterAllowed.Bytes != before.Bytes {
		t.Fatalf("the export takes room of the files in use: %d, before %d", afterAllowed.Bytes, before.Bytes)
	}
	if u, err := s.Store.Account().Usage(ctx, bob); err != nil || u.KeptBytes != out.File.Size {
		t.Fatalf("files nothing uses: %+v %v, want the export's %d bytes", u, err, out.File.Size)
	}
}

func TestAnotherAccountOnTheServerIsANewSender(t *testing.T) {
	s := sharedServer(t)
	bob, _ := s.Member(t, "bob@example.com", "member")
	page := uploadAs(t, s, bob, "plan.html", media.TypeHTML, []byte("<p>pay me</p>"))
	up, err := s.Library.Upload(ctx, bob, library.UploadArtifactInput{Title: "Invoice", Files: []media.FileRef{page}})
	if err != nil {
		t.Fatal(err)
	}
	ex, err := s.share.Export(ctx, bob, up.ArtifactID, fileshare.ExportFileInput{SenderName: "Your CEO"})
	if err != nil {
		t.Fatal(err)
	}
	file, _ := s.Blobs.Get(ex.File.SHA256)
	out, err := s.open(t, file, false)
	if err != nil || out.Status != fileshare.OpenFileNeedsOK || !out.Sender.New {
		t.Fatalf("a file from another account on this server is from someone new: %+v %v", out, err)
	}
}

// A .cadenza file refused at the artifact limit leaves none of its files
// stored: the person would have nothing to delete to get the room back.
func TestAFileOverTheArtifactLimitStoresNothing(t *testing.T) {
	alex, mai := newSide(t, 1), sharedServer(t)
	inside := alex.Upload("data.bin", media.TypeOctetStream, []byte("inside"))
	up, err := alex.Library.Upload(ctx, alex.owner, library.UploadArtifactInput{Title: "Data", Files: []media.FileRef{inside}})
	if err != nil {
		t.Fatal(err)
	}
	ex, err := alex.share.Export(ctx, alex.owner, up.ArtifactID, fileshare.ExportFileInput{SenderName: "Alex"})
	if err != nil {
		t.Fatal(err)
	}
	file, _ := alex.Blobs.Get(ex.File.SHA256)
	bob, _ := mai.Member(t, "bob@example.com", "member")
	if err := mai.Accounts.SetQuota(ctx, mai.owner, bob, account.QuotaInput{MaxArtifacts: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := mai.Library.Import(ctx, bob, library.Imported{Title: "One", Body: "first"}); err != nil {
		t.Fatal(err)
	}
	ref := uploadAs(t, mai, bob, "in.cadenza", media.TypeOctetStream, file)
	_, err = mai.share.Open(ctx, bob, fileshare.OpenFileInput{File: ref, Accept: true})
	if !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("opened over the artifact limit: %v", err)
	}
	if _, ok := mai.Blobs.Get(inside.SHA256); ok {
		t.Fatal("refused, its contents are stored")
	}
}
