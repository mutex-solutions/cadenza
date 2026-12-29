package library

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// ownedFiles signs only the files each owner has, and counts the reads.
type ownedFiles struct {
	Files
	has   map[kernel.OwnerID][]string
	reads int
}

func (f *ownedFiles) RowURLs(_ context.Context, owner kernel.OwnerID, rows [][]media.FileRef) ([]string, error) {
	f.reads++
	urls := make([]string, len(rows))
	for i, refs := range rows {
		for _, ref := range refs {
			for _, sha := range f.has[owner] {
				if urls[i] == "" && sha == ref.SHA256 {
					urls[i] = sha
				}
			}
		}
	}
	return urls, nil
}

func drawingFrom(sender, id string) PageRow {
	return PageRow{ThreadRow: ThreadRow{Thread: Thread{ID: id, Owner: "reader"}}, SharedSlug: id, From: &SharedBy{ID: sender},
		SharedPicture: &media.FileRef{Type: media.TypePNG, SHA256: "picture", PreviewSHA256: "preview"}}
}

// A received drawing shows a file its sender has: the reader having the same
// one, or nobody, is no reason to link to it.
func TestReceivedDrawingUsesOnlySendersStoredFiles(t *testing.T) {
	for _, c := range []struct {
		name string
		has  []string
		want string
	}{{"both", []string{"picture", "preview"}, "preview"}, {"no preview", []string{"picture"}, "picture"}, {"neither", nil, ""}} {
		s := Service{files: &ownedFiles{has: map[kernel.OwnerID][]string{"sender": c.has, "reader": {"preview"}}}}
		items, err := s.items(t.Context(), []PageRow{drawingFrom("sender", "copy")}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := items[0].ThumbURL; got != c.want {
			t.Errorf("%s: thumbnail %q, want %q", c.name, got, c.want)
		}
	}
}

// However many pictures a page shows, the files of each owner are read once.
func TestPicturesOfAPageAreReadOncePerOwner(t *testing.T) {
	f := &ownedFiles{has: map[kernel.OwnerID][]string{"ana": {"preview"}, "chi": {"picture"}}}
	s := Service{files: f}
	rows := []PageRow{drawingFrom("ana", "1"), drawingFrom("chi", "2"), {SharedSlug: "text", From: &SharedBy{ID: "duc"}}, drawingFrom("ana", "3")}
	items, err := s.items(t.Context(), rows, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"preview", "picture", "", "preview"} {
		if got := items[i].ThumbURL; got != want {
			t.Errorf("row %d: thumbnail %q, want %q", i, got, want)
		}
	}
	if f.reads != 2 {
		t.Errorf("%d reads of files, want one for each of the two owners with pictures", f.reads)
	}
}
