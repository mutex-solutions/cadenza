package files

import (
	"context"
	"errors"
	"fmt"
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

// openGrants gives o_1 n uploads handed out at at and never used up.
func (m *memRepo) openGrants(n int, at time.Time) {
	for i := range n {
		m.grants = append(m.grants, grant{Grant: Grant{Size: 1, UploadID: fmt.Sprint("u_", at.Unix(), "_", i)}, key: "o_1" + shaB, at: at})
	}
}

// An account has room for a fixed number of uploads that were never finished,
// also without a storage limit. Over it the answer says when to try again,
// and then it works.
func TestUploadsNeverFinishedAreCounted(t *testing.T) {
	_, r, b := newSvc()
	clock := kernel.NewFakeClock(time.Unix(1_800_000_000, 0))
	s := NewService(r, b, clock)
	r.openGrants(maxOpenGrants+personsGrants-6, clock.Now().Add(20*time.Hour)) // newest first
	r.openGrants(5, clock.Now())
	clock.Advance(20 * time.Hour)

	if err := askVideo(s, "a", 1); err != nil {
		t.Fatalf("the last one there is room for: %v", err)
	}
	err := askVideo(s, "c", 1)
	var refused *kernel.Error
	if !errors.As(err, &refused) || refused.Kind != kernel.KindRateLimited {
		t.Fatalf("one over the limit: %v", err)
	}
	if refused.Fix != "try again in 4 hours" || refused.RetryAfter.Round(time.Second) != 4*time.Hour {
		t.Fatalf("the answer: %q, %v", refused.Fix, refused.RetryAfter)
	}
	if _, err := s.PrepareAgentUpload(t.Context(), "o_1", "s_1", []media.FileRef{ref(shaA, 1)}); !kernel.Is(err, kernel.KindRateLimited) {
		t.Fatalf("an agent's upload over the limit: %v", err)
	}
	if _, err := s.PrepareUpload(t.Context(), "o_2", []media.FileRef{ref(shaA, 1)}); err != nil {
		t.Fatalf("another account: %v", err)
	}
	clock.Advance(refused.RetryAfter)
	if err := askVideo(s, "c", 1); err != nil {
		t.Fatalf("after the time it named: %v", err)
	}
}

// An agent that starts uploads without end leaves room for the person's own.
func TestAPersonUploadsWhenAgentsUsedTheirRoom(t *testing.T) {
	s, r, _ := newSvc()
	r.openGrants(maxOpenGrants, s.clock.Now())
	if _, err := s.PrepareAgentUpload(t.Context(), "o_1", "s_1", []media.FileRef{ref(shaA, 1)}); !kernel.Is(err, kernel.KindRateLimited) {
		t.Fatalf("an agent over the limit: %v", err)
	}
	if err := askVideo(s, "a", 1); err != nil {
		t.Fatalf("the person: %v", err)
	}
}

// Ten agents that each try a post with the most files many times over stay
// within the limit.
func TestManyTriesOfTheLargestPostsFit(t *testing.T) {
	const agents, files, tries = 10, 100, 20
	s, r, _ := newSvc()
	r.openGrants(agents*files*tries-files, s.clock.Now())
	refs := make([]media.FileRef, files)
	for i := range refs {
		refs[i] = ref(fmt.Sprintf("%064x", i), 1)
	}
	if _, err := s.PrepareAgentUpload(t.Context(), "o_1", "s_1", refs); err != nil {
		t.Fatalf("the last try of the last agent: %v", err)
	}
}

func TestWaitsAreSaidInWords(t *testing.T) {
	for d, want := range map[time.Duration]string{time.Millisecond: "1 minute", 61 * time.Second: "2 minutes",
		59 * time.Minute: "59 minutes", 59*time.Minute + time.Second: "1 hour", 24 * time.Hour: "24 hours"} {
		if got := inWords(d); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}
