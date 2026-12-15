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

// sharedServer is a Public server whose file sharing knows the accounts'
// quotas, as the real one does.
func sharedServer(t *testing.T) *side {
	s := newSide(t, 7)
	s.share = s.FileShare
	s.Public(t)
	return s
}

// uploadAs stores data as account who uploads it from the app.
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
	if u, _ := mai.Accounts.Usage(ctx, bob); u.Bytes < 2<<20 {
		t.Fatalf("the opened files count as the owner's: %d bytes", u.Bytes)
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
