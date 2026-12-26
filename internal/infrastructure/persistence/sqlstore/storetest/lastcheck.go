package storetest

// The last check before a file's bytes are deleted: it looks at what every
// account has stored, not only at who has the file on record.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// namedBlobs is memBlobs for an export and an import, where a picture's bytes
// are its name.
type namedBlobs struct {
	readBlobs
	names map[string]string
}

func (b namedBlobs) ReadBlob(_ context.Context, sha string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(b.names[sha])), nil
}

// refusingArchive takes no rows.
type refusingArchive struct{ account.Archive }

var errRefused = errors.New("the rows did not go in")

func (refusingArchive) ImportRows(context.Context, kernel.OwnerID, func(account.Repo) error, []account.Table) error {
	return errRefused
}

// Another account's content names a file that only the account being deleted
// has on record. Its bytes stay through the deletion, the hourly sweep and a
// failed import that brought them again; a file nothing names goes each time.
func testLastCheckSearchesEveryone(t *testing.T, s Store) {
	w := newFileWorld(s)
	w.member(t)
	// The names have the size a picture's record says, as they are its bytes.
	named, unused := w.stored(t, "old photo"), w.stored(t, "new photo")
	w.artifact(t, named, unused)
	rows := sheetExport(named)
	delete(rows, "files")
	must(t, s.Archive().ImportRows(ctx, "o_2", nil, tablesOf(rows)))

	blobs := namedBlobs{readBlobs{w.blobs}, map[string]string{named.SHA256: "old photo", unused.SHA256: "new photo"}}
	accounts := func(a account.Archive) *account.Service {
		return account.NewService(account.Deps{Store: s.Account(), Clock: w.clock, Archive: a, Blobs: blobs,
			Sweeper: files.NewDropper(s.Files(), blobs), Renderer: plainText{}})
	}
	want := func(after string) {
		t.Helper()
		for ref, kept := range map[media.FileRef]bool{named: true, unused: false} {
			if _, ok := w.blobs.objs[ref.SHA256]; ok != kept {
				t.Errorf("after %s: bytes of %s stored: %v, want %v", after, ref.Name, ok, kept)
			}
		}
	}
	var export bytes.Buffer
	must(t, accounts(s.Archive()).Export(ctx, owner, &export))
	must(t, accounts(s.Archive()).DeleteSelf(ctx, owner, "ana@example.com"))
	want("the deletion")
	w.sweep(t, 0)
	want("the sweep")

	clear(w.blobs.objs)
	w.member(t)
	_, err := accounts(refusingArchive{s.Archive()}).Import(ctx, owner, "", bytes.NewReader(export.Bytes()), int64(export.Len()))
	if !errors.Is(err, errRefused) {
		t.Fatalf("the import returned %v, want the refusal", err)
	}
	want("the failed import")
}

// While files are being deleted, after the search for their uses, one draft
// attaches a file and another only writes a file's hash, which it couldn't
// show. The attached one stays. The other goes, and nobody is told it is still
// there: attaching it asks for its bytes again, and then it is whole.
func testUseDuringLastCheck(t *testing.T, s Store) {
	w := newFileWorld(s)
	first, attached, written := picture("first"), w.uploaded(t, "attached"), picture("written")
	w.blobs.put(first)
	w.blobs.put(written)
	draft := func(ref media.FileRef, files ...media.FileRef) error {
		_, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: ref.Name, Body: "![](file:" + ref.SHA256 + ")", Files: files})
		return err
	}
	must(t, w.files.DropEach(ctx, []string{first.SHA256, attached.SHA256, written.SHA256}, func(sha string, err error) bool {
		must(t, err)
		if sha == first.SHA256 {
			must(t, draft(attached, attached))
			must(t, draft(written))
		}
		return true
	}))
	w.wantKept(t, attached)
	w.wantGone(t, first, written)

	if err := draft(written, written); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("attaching a file whose bytes are gone: %v, want a refusal", err)
	}
	w.uploaded(t, "written")
	must(t, draft(written, written))
	w.wantKept(t, written)
}

// countedDrops counts the calls that delete files: each searches everything.
type countedDrops struct {
	sharing.Files
	calls int
}

func (f *countedDrops) DropUnused(c context.Context, shas []string) error {
	f.calls++
	return f.Files.DropUnused(c, shas)
}

// One search serves the files of all copies a sweep empties.
func testCopiesShareLastCheck(t *testing.T, s Store) {
	w := newFileWorld(s)
	one, two := w.stored(t, "one"), w.stored(t, "two")
	w.remove(t, w.received(t, one))
	w.remove(t, w.received(t, two))
	w.clock.Advance(library.DeleteGrace)
	drops := &countedDrops{Files: w.files}
	n, err := w.sharingOver(s.Sharing(), drops).Sweep(ctx)
	must(t, err)
	if n != 2 || drops.calls != 1 {
		t.Errorf("%d copies emptied with %d searches, want 2 with one", n, drops.calls)
	}
	w.wantGone(t, one, two)
}
