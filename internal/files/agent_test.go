package files

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// An agent learns nothing from a hash: a stored file it may not use gets a
// signed upload like a new one, whatever the size it claims, and only a file
// nobody stored is recorded as its upload.
func TestPrepareAgentUpload(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	blobs.objects[shaA] = 10 // someone else's file
	never := func(context.Context, string) (bool, error) { return false, nil }
	for _, size := range []int64{10, 11} {
		out, err := s.PrepareAgentUpload(ctx, "o_1", "s_1", []media.FileRef{ref(shaA, size)}, never)
		if err != nil || len(out.Existing) != 0 || len(out.Uploads) != 1 {
			t.Fatalf("size %d: an unusable stored file must look new: %+v, %v", size, out, err)
		}
	}
	if up, _ := s.UploadedBy(ctx, "o_1", shaA, "s_1"); up {
		t.Fatal("asking to upload a stored file is not uploading it")
	}
	out, err := s.PrepareAgentUpload(ctx, "o_1", "s_1", []media.FileRef{ref(shaB, 5)}, never)
	if err != nil || len(out.Uploads) != 1 {
		t.Fatalf("new file: %+v, %v", out, err)
	}
	if up, _ := s.UploadedBy(ctx, "o_1", shaB, "s_1"); !up {
		t.Fatal("the first upload of a new file is the session's")
	}
	if up, _ := s.UploadedBy(ctx, "o_1", shaB, "s_2"); up {
		t.Fatal("uploads are per session")
	}
	always := func(context.Context, string) (bool, error) { return true, nil }
	out, _ = s.PrepareAgentUpload(ctx, "o_1", "s_1", []media.FileRef{ref(shaA, 10)}, always)
	if len(out.Existing) != 1 || len(out.Uploads) != 0 {
		t.Fatalf("a usable stored file needs no upload: %+v", out)
	}
}
