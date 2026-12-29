package files

import (
	"errors"
	"testing"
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
