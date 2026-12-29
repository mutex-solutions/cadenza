package files

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

func TestWriteGeneratedRollsBackOnlyNewUnusedBytes(t *testing.T) {
	for _, state := range []string{"new", "existing", "pinned", "recorded"} {
		t.Run(state, func(t *testing.T) {
			s, repo, b := newSvc()
			data := []byte("page")
			r := ref(hashOf(data), 4)
			switch state {
			case "existing":
				b.putBytes(r.SHA256, data)
			case "pinned":
				defer s.dropper.LockFiles([]string{r.SHA256})()
			case "recorded":
				repo.recs["other"] = Record{SHA256: r.SHA256}
			}
			stale := errors.New("version changed")
			err := s.WriteGenerated(t.Context(), "o_1", r, data, func(RecordFiles) error { return stale })
			if !errors.Is(err, stale) {
				t.Fatal(err)
			}
			if _, exists := b.objects[r.SHA256]; exists != (state != "new") {
				t.Fatalf("stored after failure: %v", exists)
			}
		})
	}
}

// recordReads counts how often a file's record is looked up.
type recordReads struct {
	*memRepo
	n int
}

func (r *recordReads) GetFile(ctx context.Context, owner kernel.OwnerID, sha string) (*Record, error) {
	r.n++
	return r.memRepo.GetFile(ctx, owner, sha)
}

// The caller of a fresh read has just looked for the file's record, so the
// session's own upload is enough to go by. Without one the record decides.
func TestAFreshUploadIsReadByItsGrant(t *testing.T) {
	data := []byte("a drawing")
	r := ref(hashOf(data), int64(len(data)))
	for _, c := range []struct {
		name     string
		uploader string // whose upload brought the bytes
		recorded bool   // since the caller looked
		ok       bool
		reads    int
	}{
		{"its own upload", "s_1", false, true, 0},
		{"its own upload, recorded since", "s_1", true, true, 0},
		{"another session's upload", "s_2", false, false, 1},
		{"another session's upload, recorded since", "s_2", true, true, 1},
	} {
		for _, anyHash := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, any hash %v", c.name, anyHash), func(t *testing.T) {
				_, mem, blobs := newSvc()
				blobs.anyHash = anyHash
				repo := &recordReads{memRepo: mem}
				s := NewService(repo, blobs, kernel.NewFakeClock(time.Now()))
				if _, err := s.PrepareAgentUpload(t.Context(), "o_1", c.uploader, []media.FileRef{r}); err != nil {
					t.Fatal(err)
				}
				blobs.putBytes(r.SHA256, data)
				if anyHash { // the bytes under the hash, as once they are recorded
					if blobs.data == nil {
						blobs.data = map[string][]byte{}
					}
					blobs.data[r.SHA256] = data
				}
				if c.recorded {
					if err := mem.SaveFile(t.Context(), &Record{Owner: "o_1", SHA256: r.SHA256, Size: r.Size}); err != nil {
						t.Fatal(err)
					}
				}
				b, err := s.ReadAgentUpload(t.Context(), "o_1", "s_1", r, true, 100)
				if c.ok && (err != nil || !bytes.Equal(b, data)) || !c.ok && !kernel.HasReason(err, kernel.ReasonNotUploaded) {
					t.Fatalf("read %q, %v", b, err)
				}
				if repo.n != c.reads {
					t.Errorf("looked up the record %d times, want %d", repo.n, c.reads)
				}
			})
		}
	}
}
