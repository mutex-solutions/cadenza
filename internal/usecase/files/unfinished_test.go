package files

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

const videoSize = 500 << 20

// askVideo asks for an upload of file c at this size. The accounts here may
// store 500 MB, so they may have 1524 MB unfinished: three videos.
func askVideo(s *Service, c string, size int64) error {
	_, err := s.PrepareUpload(context.Background(), "o_1", []media.FileRef{{SHA256: strings.Repeat(c, 64), Size: size, Type: "video/mp4", Name: "v.mp4"}})
	return err
}

// Asking for a file at a tiny size first must not make the request at its real
// size count as asked for already.
func TestAnUploadAskedForSmallFirstCountsAtItsRealSize(t *testing.T) {
	s, r, _ := newSvc()
	s.UseQuota(&quotaRepo{repo: r, max: videoSize})
	files := strings.Split("abcdef", "")
	for _, c := range files {
		if err := askVideo(s, c, 1); err != nil {
			t.Fatal(err)
		}
	}
	granted := 0
	for _, c := range files {
		if askVideo(s, c, videoSize) == nil {
			granted++
		}
	}
	if granted != 3 {
		t.Fatalf("%d uploads of 500 MB were handed out, want 3", granted)
	}
}

// A store that can't check hashes keeps an upload of bytes it has under a key
// of its own each time, so asking again takes room again. It is the same for
// bytes it doesn't have: the answer must not tell which files are stored.
func TestEachUploadCountsWhereTheStoreCantCheckHashes(t *testing.T) {
	for name, stored := range map[string]bool{"stored for somebody": true, "not stored": false} {
		t.Run(name, func(t *testing.T) {
			s, r, b := newSvc()
			s.UseQuota(&quotaRepo{repo: r, max: videoSize})
			b.anyHash = true
			if stored {
				b.objects[strings.Repeat("a", 64)] = videoSize
			}
			for range 3 {
				if err := askVideo(s, "a", videoSize); err != nil {
					t.Fatal(err)
				}
			}
			if err := askVideo(s, "a", videoSize); !kernel.Is(err, kernel.KindForbidden) {
				t.Fatalf("a fourth upload: %v", err)
			}
		})
	}
}

// grantHook runs before once, as the next grant is about to be stored.
type grantHook struct {
	*memRepo
	before func()
}

func (r *grantHook) GrantUpload(ctx context.Context, o kernel.OwnerID, sha string, g Grant, at, expired time.Time) error {
	if f := r.before; f != nil {
		r.before = nil
		f()
	}
	return r.memRepo.GrantUpload(ctx, o, sha, g, at, expired)
}

// The count and the grants it allows are one step: another call can't count
// in between.
func TestUploadsAskedForAtOnceStayWithinTheLimit(t *testing.T) {
	_, mem, blobs := newSvc()
	repo := &grantHook{memRepo: mem}
	s := NewService(repo, blobs, kernel.NewFakeClock(time.Unix(100, 0)))
	s.UseQuota(&quotaRepo{repo: mem, max: videoSize})
	for _, c := range []string{"a", "b"} {
		if err := askVideo(s, c, videoSize); err != nil {
			t.Fatal(err)
		}
	}
	free := true
	repo.before = func() {
		m := &s.quotaLocks.stripes[s.quotaLocks.stripe("o_1")]
		if free = m.TryLock(); free {
			m.Unlock()
		}
	}
	if err := askVideo(s, "c", videoSize); err != nil {
		t.Fatal(err)
	}
	if free {
		t.Fatal("another call could count before this one's upload was stored")
	}
	if err := askVideo(s, "d", videoSize); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("a fourth upload: %v", err)
	}
}
