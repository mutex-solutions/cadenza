package fileshare_test

import (
	"bytes"
	"crypto/ed25519"
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestDrawingExportCountsDistinctPhotos(t *testing.T) {
	s := newSide(t, 1)
	photo := s.Upload("one.png", media.TypePNG, []byte("photo"))
	id, in := s.reviewDrawing(t, "Plan", photo)
	x, err := s.Library.Resolve(ctx, library.Caller{Account: s.owner}, id, librarydomain.RoleEdit)
	if err != nil {
		t.Fatal(err)
	}
	in.Inside = append(in.Inside, photo)
	for i := 1; i <= 19; i++ {
		if i > 1 {
			in.Inside = append(in.Inside, s.Upload("photo.png", media.TypePNG, []byte(fmt.Sprint(i))))
		}
		if i != 1 && i < 18 {
			continue
		}
		in.File = s.Upload("map.excalidraw", media.TypeOctetStream, []byte(fmt.Sprintf(`{"type":"excalidraw","elements":[],"version":%d}`, i)))
		in.BaseVersion++
		if _, err = s.Library.SaveDrawing(ctx, x, in); err != nil {
			t.Fatal(err)
		}
		out, err := s.Library.Export(ctx, s.owner, id, 0)
		if err != nil || len(out.Files) != i+2 {
			t.Errorf("%d photos: got %d files, %v", i, len(out.Files), err)
		}
	}
}

func TestDrawingImportOnlyAllowsExtraPhotos(t *testing.T) {
	s := newSide(t, 1)
	refs := []media.FileRef{
		s.Upload("map.webp", media.TypeWebP, []byte("preview")),
		s.Upload("map.excalidraw", media.TypeOctetStream, []byte(`{"type":"excalidraw","elements":[]}`)),
	}
	for i := range 21 {
		refs = append(refs, s.Upload("photo.png", media.TypePNG, []byte(fmt.Sprint(i))))
	}
	for _, tc := range []struct {
		kind   string
		files  []media.FileRef
		accept bool
	}{
		{librarydomain.KindDrawing, refs[:22], true},
		{librarydomain.KindDrawing, refs, false},
		{librarydomain.KindUpload, refs[:21], false},
		{librarydomain.KindDrawing, refs[2:], false},
		{librarydomain.KindDrawing, append(refs[:20:20], s.Upload("notes.pdf", media.TypePDF, []byte("notes"))), false},
	} {
		m := cadenzafile.Manifest{Sender: cadenzafile.Sender{Name: "Alex"}, Artifact: cadenzafile.Artifact{ID: "t_1", Title: "Map", Version: 1, Kind: tc.kind, Files: tc.files}}
		var file bytes.Buffer
		key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32))
		if err := cadenzafile.Write(ctx, &file, m, cadenzafile.Content{}, key, s.Blobs.ReadBlob); err != nil {
			t.Fatal(err)
		}
		_, err := newSide(t, 2).open(t, file.Bytes(), true)
		if tc.accept && err != nil || !tc.accept && !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s with %d files: want accept=%v, got %v", tc.kind, len(tc.files), tc.accept, err)
		}
	}
}
