package files

import (
	"context"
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
// none), a stored file never gets an upload link, whoever asks and whatever
// size they claim: the link would let them replace it. The owner's own file
// is listed as existing; bytes stored for no record of this owner are
// refused, never handed over.
func TestNoOverwriteWithoutStoreChecksums(t *testing.T) {
	s, _, blobs := newSvc()
	blobs.anyHash = true
	ctx := context.Background()
	uploadAs(t, s, blobs, "o_1", ref(shaA, 10))
	if err := s.Confirm(ctx, "o_1", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatal(err)
	}
	for _, r := range []media.FileRef{ref(shaA, 10), ref(shaA, 99)} {
		out, err := s.PrepareAgentUpload(ctx, "o_1", "s_attacker", []media.FileRef{r})
		if err != nil || len(out.Uploads) != 0 || len(out.Existing) != 1 {
			t.Fatalf("%s size %d: %+v, %v", r.SHA256[:4], r.Size, out, err)
		}
	}
	blobs.objects[shaB] = 7 // stored for another account
	puts := blobs.puts
	if _, err := s.PrepareAgentUpload(ctx, "o_1", "s_attacker", []media.FileRef{ref(shaB, 7)}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("an agent: %v", err)
	}
	if _, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{ref(shaB, 7)}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a person: %v", err)
	}
	if blobs.puts != puts {
		t.Fatal("an upload was signed for a stored file")
	}
	const shaC = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	if out, _ := s.PrepareAgentUpload(ctx, "o_1", "s_attacker", []media.FileRef{ref(shaC, 3)}); len(out.Uploads) != 1 {
		t.Fatalf("a new file still gets an upload: %+v", out)
	}
}
