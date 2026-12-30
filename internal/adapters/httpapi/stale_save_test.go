package httpapi_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// fileReads counts the files a save reads or looks up.
type fileReads struct {
	library.Files
	n int
}

func (f *fileReads) ReadConfirmed(ctx context.Context, ref media.FileRef, limit int64) ([]byte, error) {
	f.n++
	return f.Files.ReadConfirmed(ctx, ref, limit)
}

func (f *fileReads) Confirm(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) error {
	f.n += len(refs)
	return f.Files.Confirm(ctx, owner, refs)
}

// drawings are n new scenes of Mai's.
func (w *together) drawings(t *testing.T, name string, n int) []media.FileRef {
	t.Helper()
	var out []media.FileRef
	for i := range n {
		word := fmt.Sprint(name, i)
		out = append(out, w.reviewPut(t, w.maiToken, word+".excalidraw", media.TypeOctetStream,
			`{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"`+word+`"}]}`))
	}
	return out
}

// A save made from an older version is refused before its files are read and
// before any other version is.
func TestAStaleNoteSaveReadsNoFilesAndNoHistory(t *testing.T) {
	w, note, _ := newSharedNote(t)
	x := w.editor(t, note)
	first := w.drawings(t, "first", 2)
	_, err := w.Library.SaveNote(t.Context(), x, library.NoteSave{BaseVersion: 1, Body: "two", Files: first})
	w.must(t, err)
	_, err = w.Library.SaveNote(t.Context(), x, library.NoteSave{BaseVersion: 2, Body: "three"})
	w.must(t, err)
	for name, in := range map[string]library.NoteSave{
		"files of an older version":   {BaseVersion: 1, Body: "mine", Files: first},
		"new files":                   {BaseVersion: 1, Body: "mine", Files: w.drawings(t, "new", 2)},
		"new files, the same words":   {BaseVersion: 1, Body: "three", Files: w.drawings(t, "other", 2)},
		"a version that is not there": {BaseVersion: 9, Body: "mine", Files: first},
	} {
		s, f := &reads{Store: w.Store.Library()}, &fileReads{Files: w.Files}
		if _, err := w.overWithFiles(s, f).SaveNote(t.Context(), x, in); !kernel.HasReason(err, kernel.ReasonStale) {
			t.Errorf("%s: %v, want that the note changed", name, err)
		}
		if s.posts != 0 || f.n != 0 {
			t.Errorf("%s: the refused save read %d versions and %d files", name, s.posts, f.n)
		}
	}
}

// Files that are the latest version's but for how they are described are
// compared with that version alone.
func TestASaveAgainWithOtherFileDetailsReadsNoHistory(t *testing.T) {
	w, note, _ := newSharedNote(t)
	x := w.editor(t, note)
	files := w.drawings(t, "map", 2)
	_, err := w.Library.SaveNote(t.Context(), x, library.NoteSave{BaseVersion: 1, Body: "two", Files: files})
	w.must(t, err)
	renamed, resized := slices.Clone(files), slices.Clone(files)
	renamed[0].Name = "other.excalidraw"
	resized[0].Width, resized[0].Height = 10, 10
	for name, c := range map[string]struct {
		files []media.FileRef
		stale bool
	}{"another name": {renamed, true}, "another size on screen": {resized, false}} {
		s := &reads{Store: w.Store.Library()}
		out, err := w.overWithFiles(s, w.Files).SaveNote(t.Context(), x, library.NoteSave{BaseVersion: 1, Body: "two", Files: c.files})
		if kernel.HasReason(err, kernel.ReasonStale) != c.stale || !c.stale && (err != nil || out.Version != 2) {
			t.Errorf("%s: version %d, %v", name, out.Version, err)
		}
		if s.posts != 0 {
			t.Errorf("%s: read every version %d times", name, s.posts)
		}
	}
}

// A drawing that is in the note already was checked when it came: saving the
// words around it, or the same save again, does not open it.
func TestASaveOpensOnlyItsNewDrawings(t *testing.T) {
	w, note, _ := newSharedNote(t)
	x := w.editor(t, note)
	files := w.drawings(t, "map", 2)
	d := func() *drawingReads {
		return &drawingReads{Store: w.Store.Library(), Files: w.Files, reads: map[string]int{}, t: t}
	}
	for _, c := range []struct {
		name  string
		in    library.NoteSave
		reads int
		saved int
	}{
		{"two new drawings", library.NoteSave{BaseVersion: 1, Body: "two", Files: files}, 2, 2},
		{"the same save again", library.NoteSave{BaseVersion: 1, Body: "two", Files: files}, 0, 2},
		{"other words", library.NoteSave{BaseVersion: 2, Body: "three", Files: files}, 0, 3},
		{"one more", library.NoteSave{BaseVersion: 3, Body: "four", Files: append(w.drawings(t, "more", 1), files...)}, 1, 4},
	} {
		r := d()
		out, err := w.overWithFiles(r, r).SaveNote(t.Context(), x, c.in)
		w.must(t, err)
		if len(r.reads) != c.reads || out.Version != c.saved {
			t.Errorf("%s: opened %d drawings and answered version %d, want %d and %d", c.name, len(r.reads), out.Version, c.reads, c.saved)
		}
	}
}

func TestAStaleDrawingSaveReadsNoFiles(t *testing.T) {
	w := newTogether(t)
	id, _ := w.reviewDrawing(t)
	x := w.editor(t, id)
	second := specmap.DrawingFromSpec(w.reviewScene(t, w.maiToken, "second"))
	second.BaseVersion = 1
	_, err := w.Library.SaveDrawing(t.Context(), x, second)
	w.must(t, err)
	f := &fileReads{Files: w.Files}
	lib := w.overWithFiles(w.Store.Library(), f)
	third := specmap.DrawingFromSpec(w.reviewScene(t, w.maiToken, "third"))
	third.BaseVersion = 1
	if _, err := lib.SaveDrawing(t.Context(), x, third); !kernel.HasReason(err, kernel.ReasonStale) {
		t.Errorf("a stale save: %v", err)
	}
	if f.n != 0 {
		t.Errorf("the refused save read %d files", f.n)
	}
	// The same drawing again still answers with the version it made.
	if out, err := lib.SaveDrawing(t.Context(), x, second); err != nil || out.Version != 2 {
		t.Errorf("the same save again: %+v %v", out, err)
	}
}

// The owner is let in with the drawing already read. A save from the version
// read then needs no other look; one from an older version is still refused
// before its files are read.
func TestTheOwnersStaleDrawingSaveReadsNoFiles(t *testing.T) {
	w := newTogether(t)
	id, _ := w.reviewDrawing(t)
	f := &fileReads{Files: w.Files}
	lib := w.overWithFiles(w.Store.Library(), f)
	save := func(word string) error {
		x, err := w.Library.Resolve(t.Context(), library.Caller{Account: w.ana}, id, librarydomain.RoleEdit)
		w.must(t, err)
		in := specmap.DrawingFromSpec(w.reviewScene(t, w.anaToken, word))
		in.BaseVersion = 1
		f.n = 0
		_, err = lib.SaveDrawing(t.Context(), x, in)
		return err
	}
	if err := save("second"); err != nil || f.n == 0 {
		t.Fatalf("a save from the latest version: %v, %d files read", err, f.n)
	}
	if err := save("third"); !kernel.HasReason(err, kernel.ReasonStale) || f.n != 0 {
		t.Errorf("a stale save: %v, %d files read", err, f.n)
	}
}
