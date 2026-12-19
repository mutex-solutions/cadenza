package files

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// An agent learns nothing from a hash: a stored file it didn't post first
// gets a signed upload like a new one, whatever size it claims.
func TestPrepareAndConfirmAgentUpload(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	uploadAs(t, s, blobs, "o_1", ref(shaA, 10))
	if err := s.Confirm(ctx, "o_1", []media.FileRef{ref(shaA, 10)}); err != nil { // someone else's file
		t.Fatal(err)
	}
	for _, size := range []int64{10, 11} {
		out, err := s.PrepareAgentUpload(ctx, "o_1", "s_1", []media.FileRef{ref(shaA, size)})
		if err != nil || len(out.Existing) != 0 || len(out.Uploads) != 1 {
			t.Fatalf("size %d: another's stored file must look new: %+v, %v", size, out, err)
		}
	}
	if use, _ := s.FileUse(ctx, "o_1", shaA, "s_1"); !use.Stored || use.Mine {
		t.Fatalf("someone else's file: %+v", use)
	}
}

// The session whose post confirms a file first is its uploader; only it
// sees the file as existing.
func TestFirstPosterIsTheUploader(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	if _, err := s.PrepareAgentUpload(ctx, "o_1", "s_1", []media.FileRef{ref(shaB, 5)}); err != nil {
		t.Fatal(err)
	}
	blobs.put(shaB, 5) // s_1 put new bytes through its grant
	if err := s.ConfirmAgent(ctx, "o_1", "s_1", []media.FileRef{ref(shaB, 5)}); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmAgent(ctx, "o_1", "s_2", []media.FileRef{ref(shaB, 5)}); err != nil {
		t.Fatal(err)
	}
	if use, _ := s.FileUse(ctx, "o_1", shaB, "s_1"); !use.Mine || use.Size != 5 {
		t.Fatalf("the first poster is the uploader: %+v", use)
	}
	if use, _ := s.FileUse(ctx, "o_1", shaB, "s_2"); use.Mine {
		t.Fatal("a later poster is not")
	}
	if out, _ := s.PrepareAgentUpload(ctx, "o_1", "s_1", []media.FileRef{ref(shaB, 5)}); len(out.Existing) != 1 {
		t.Fatalf("its own file needs no upload: %+v", out)
	}
	if out, _ := s.PrepareAgentUpload(ctx, "o_1", "s_2", []media.FileRef{ref(shaB, 5)}); len(out.Existing) != 0 {
		t.Fatalf("another session's file is not listed: %+v", out)
	}
}

// On a store that takes any bytes under a hash (S3 with CADENZA_S3_CHECKSUM=
// none), asking for an upload of a stored file gets the same answer as for a
// new file, whoever asks, so it says nothing about what is stored; but the
// upload goes to a spare key, so it can't replace the file. Only the file's
// want bytes confirm, and the owner's own file still needs no upload.
func TestNoOverwriteWithoutStoreChecksums(t *testing.T) {
	s, _, blobs := newSvc()
	blobs.anyHash = true
	ctx := context.Background()
	want := []byte("the owner's report")
	sha := hashOf(want)
	r := media.FileRef{SHA256: sha, Size: int64(len(want)), Type: media.TypePDF, Name: "r.pdf"}
	if _, err := s.PrepareAgentUpload(ctx, "o_1", "s_author", []media.FileRef{r}); err != nil {
		t.Fatal(err)
	}
	blobs.putBytes(sha, want)
	if err := s.ConfirmAgent(ctx, "o_1", "s_author", []media.FileRef{r}); err != nil {
		t.Fatal(err)
	}
	if out, _ := s.PrepareAgentUpload(ctx, "o_1", "s_author", []media.FileRef{r}); len(out.Existing) != 1 {
		t.Fatalf("its own file needs no upload: %+v", out)
	}

	const fresh = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	newFile, err := s.PrepareUpload(ctx, "o_2", []media.FileRef{{SHA256: fresh, Size: r.Size, Type: r.Type, Name: r.Name}})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := s.PrepareUpload(ctx, "o_2", []media.FileRef{r})
	if err != nil || len(stored.Uploads) != 1 || len(stored.Existing) != len(newFile.Existing) {
		t.Fatalf("a stored file must look like a new one: %+v, %v", stored, err)
	}
	blobs.putBytes(sha, []byte("other bytes, same size")[:len(want)])
	if !bytes.Equal(blobs.data[sha], want) {
		t.Fatal("the stored file was replaced")
	}
	if err := s.Confirm(ctx, "o_2", []media.FileRef{r}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("other bytes confirmed: %v", err)
	}
	if len(blobs.staged) != 0 {
		t.Fatal("the spare key was left behind")
	}

	// The want bytes from another account count, deduplicated.
	if _, err := s.PrepareUpload(ctx, "o_2", []media.FileRef{r}); err != nil {
		t.Fatal(err)
	}
	blobs.putBytes(sha, want)
	if err := s.Confirm(ctx, "o_2", []media.FileRef{r}); err != nil {
		t.Fatalf("the want bytes: %v", err)
	}
	if len(blobs.staged) != 0 {
		t.Fatal("the spare key was left behind")
	}
}

// Without store checksums, a new upload is kept only if its bytes have the
// hash: other bytes are dropped, so nobody can park them under someone
// else's hash.
func TestNewUploadCheckedWithoutStoreChecksums(t *testing.T) {
	s, _, blobs := newSvc()
	blobs.anyHash = true
	ctx := context.Background()
	want := []byte("want bytes")
	r := media.FileRef{SHA256: hashOf(want), Size: int64(len(want)), Type: media.TypePDF, Name: "r.pdf"}
	if _, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{r}); err != nil {
		t.Fatal(err)
	}
	blobs.putBytes(r.SHA256, []byte("fake bytes"))
	if err := s.Confirm(ctx, "o_1", []media.FileRef{r}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("other bytes confirmed: %v", err)
	}
	if _, ok := blobs.objects[r.SHA256]; ok {
		t.Fatal("the wrong bytes were kept")
	}
	if _, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{r}); err != nil {
		t.Fatal(err)
	}
	blobs.putBytes(r.SHA256, want)
	if err := s.Confirm(ctx, "o_1", []media.FileRef{r}); err != nil {
		t.Fatalf("the want bytes: %v", err)
	}
}

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
