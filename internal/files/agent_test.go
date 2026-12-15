package files

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// An agent learns nothing from a hash: a stored file it didn't upload gets a
// signed upload like a new one, whatever size it claims, and only a file
// nobody stored is recorded as its upload.
func TestPrepareAgentUpload(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	blobs.objects[shaA] = 10 // someone else's file
	for _, size := range []int64{10, 11} {
		out, err := s.PrepareAgentUpload(ctx, "o_1", "s_1", []media.FileRef{ref(shaA, size)})
		if err != nil || len(out.Existing) != 0 || len(out.Uploads) != 1 {
			t.Fatalf("size %d: another session's stored file must look new: %+v, %v", size, out, err)
		}
	}
	if up, _ := s.UploadedBy(ctx, "o_1", shaA, "s_1"); up {
		t.Fatal("asking to upload a stored file is not uploading it")
	}
	out, err := s.PrepareAgentUpload(ctx, "o_1", "s_1", []media.FileRef{ref(shaB, 5)})
	if err != nil || len(out.Uploads) != 1 {
		t.Fatalf("new file: %+v, %v", out, err)
	}
	if up, _ := s.UploadedBy(ctx, "o_1", shaB, "s_1"); !up {
		t.Fatal("the first upload of a new file is the session's")
	}
	if up, _ := s.UploadedBy(ctx, "o_1", shaB, "s_2"); up {
		t.Fatal("uploads are per session")
	}
	blobs.objects[shaB] = 5 // the session put the bytes
	out, _ = s.PrepareAgentUpload(ctx, "o_1", "s_1", []media.FileRef{ref(shaB, 5)})
	if len(out.Existing) != 1 || len(out.Uploads) != 0 {
		t.Fatalf("its own stored file needs no upload: %+v", out)
	}
	if out, _ = s.PrepareAgentUpload(ctx, "o_1", "s_2", []media.FileRef{ref(shaB, 5)}); len(out.Existing) != 0 {
		t.Fatalf("another session's upload is not listed: %+v", out)
	}
}
