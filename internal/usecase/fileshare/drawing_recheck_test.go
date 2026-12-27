package fileshare_test

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A drawing may hold 20 photos. Each such drawing can be saved, so each must
// be exportable: with 19 or 20 photos the export is refused outright.
func TestRecheckDrawingWithTheMostPhotosIsExported(t *testing.T) {
	for _, photos := range []int{18, 19, 20} {
		s := newSide(t, 1)
		first := s.Upload("one.png", media.TypePNG, []byte("photo"))
		id, in := s.reviewDrawing(t, "Plan", first)
		x, err := s.Library.Resolve(ctx, library.Caller{Account: s.owner}, id, librarydomain.RoleEdit)
		if err != nil {
			t.Fatal(err)
		}
		in.Inside = []media.FileRef{first}
		for i := 2; i <= photos; i++ {
			in.Inside = append(in.Inside, s.Upload("photo.png", media.TypePNG, []byte(fmt.Sprint("photo ", i))))
		}
		in.File = s.Upload("map.excalidraw", media.TypeOctetStream, []byte(fmt.Sprintf(`{"type":"excalidraw","elements":[],"version":%d}`, photos)))
		in.BaseVersion = 1
		if _, err = s.Library.SaveDrawing(ctx, x, in); err != nil {
			t.Fatalf("%d photos: the save: %v", photos, err)
		}
		out, err := s.share.Export(ctx, s.owner, id, fileshare.ExportFileInput{SenderName: "Alex"})
		if err != nil {
			t.Errorf("a drawing with %d photos was saved and can't be exported: %v", photos, err)
			continue
		}
		data, _ := s.Blobs.Get(out.File.SHA256)
		other := newSide(t, 2)
		opened, err := other.open(t, data, true)
		if err != nil || opened.Files != photos+2 {
			t.Errorf("%d photos: opened %d files, %v", photos, opened.Files, err)
		}
		for _, f := range in.Inside {
			if _, has := other.Blobs.Get(f.SHA256); !has {
				t.Errorf("%d photos: photo %s did not come", photos, f.SHA256[:12])
			}
		}
	}
}
