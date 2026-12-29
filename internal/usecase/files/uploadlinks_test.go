package files

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// The links of files that go up together last until the last one can start on
// a slow connection, and never as long as the grants.
func TestUploadLinksLastForTheWholeBatch(t *testing.T) {
	for bytes, want := range map[int64]time.Duration{
		0:       UploadTTL,
		2 << 20: UploadTTL + 1024*time.Second,
		1 << 40: maxUploadTTL,
	} {
		if got := startWithin(bytes); got != want {
			t.Errorf("%d bytes: %v, want %v", bytes, got, want)
		}
	}
	s, _, blobs := newSvc()
	if _, err := s.PrepareUpload(t.Context(), "o_1", []media.FileRef{ref(shaA, 10<<20), ref(shaB, 10<<20)}); err != nil {
		t.Fatal(err)
	}
	if want := startWithin(20 << 20); blobs.putTTL != want {
		t.Errorf("a link lasts %v, want %v", blobs.putTTL, want)
	}
}
