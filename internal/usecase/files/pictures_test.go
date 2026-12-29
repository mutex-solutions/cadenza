package files

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

func (m *memRepo) KeepSharp(_ context.Context, owner kernel.OwnerID) (bool, error) {
	return m.sharp[owner], nil
}

func (m *memRepo) SetKeepSharp(_ context.Context, owner kernel.OwnerID, sharp bool, _ time.Time) error {
	if m.sharp == nil {
		m.sharp = map[kernel.OwnerID]bool{}
	}
	m.sharp[owner] = sharp
	return nil
}

func TestKeepSharpIsTheOwnersOwn(t *testing.T) {
	s, _, _ := newSvc()
	ctx := context.Background()
	if err := s.SetKeepSharp(ctx, "o_1", true); err != nil {
		t.Fatal(err)
	}
	mine, err := s.KeepSharp(ctx, "o_1")
	other, err2 := s.KeepSharp(ctx, "o_2")
	if err != nil || err2 != nil || !mine || other {
		t.Fatalf("o_1 %v %v, o_2 %v %v", mine, err, other, err2)
	}
}

// A stored reference gets a link only when its owner has the file.
func TestRowURLs(t *testing.T) {
	s, repo, blobs := newSvc()
	ctx := context.Background()
	for owner, sha := range map[kernel.OwnerID]string{"o_1": shaA, "o_2": shaB} {
		if err := repo.SaveFile(ctx, &Record{Owner: owner, SHA256: sha, Size: 10}); err != nil {
			t.Fatal(err)
		}
	}
	rows := [][]media.FileRef{{ref(shaB, 10), ref(shaA, 10)}, {ref(shaB, 10)}, {{SHA256: "nope"}}, nil}
	urls, err := s.RowURLs(ctx, "o_1", rows)
	if err != nil || len(urls) != 4 {
		t.Fatalf("RowURLs = %v, %v", urls, err)
	}
	if u := urls[0]; !strings.Contains(u, shaA) || !strings.Contains(u, "type=image/webp") || !strings.Contains(u, "name=a.webp") {
		t.Errorf("first file of the owner's: %q", u)
	}
	if urls[1]+urls[2]+urls[3] != "" {
		t.Errorf("rows without a file of the owner's have links: %q", urls[1:])
	}
	blobs.fail = true
	if urls, err = s.RowURLs(ctx, "o_1", rows); err != nil || urls[0] != "" {
		t.Errorf("storage that signs nothing leaves the row without a picture: %q, %v", urls, err)
	}
}

func TestRowURLsTriesTheNextOwnedPicture(t *testing.T) {
	s, repo, blobs := newSvc()
	ctx := context.Background()
	for _, sha := range []string{shaA, shaB} {
		if err := repo.SaveFile(ctx, &Record{Owner: "o_1", SHA256: sha, Size: 10}); err != nil {
			t.Fatal(err)
		}
	}
	blobs.failGet = shaA
	urls, err := s.RowURLs(ctx, "o_1", [][]media.FileRef{{ref(shaA, 10), ref(shaB, 10)}})
	if err != nil || !strings.Contains(urls[0], shaB) {
		t.Fatalf("missing fallback picture: %q, %v", urls, err)
	}
}
