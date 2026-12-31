package storetest

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
)

// Pause cleanup at the last holder check. A grant and PUT both finish
// before the check returns, before cleanup may delete the object.
type atHolderCheck struct {
	files.Repo
	checks int
	upload func()
}

func (r *atHolderCheck) FileHolders(c context.Context, sha string) (int, error) {
	n, err := r.Repo.FileHolders(c, sha)
	r.checks--
	if r.checks == 0 {
		r.upload()
	}
	return n, err
}

func testUploadKeptAtDelete(t *testing.T, s Store) {
	for _, kind := range []string{"rollback", "drawing"} {
		inBothStorages(t, s, kind, func(t *testing.T, w *keptWorld) {
			r := &atHolderCheck{Repo: s.Files(), checks: 1, upload: func() { w.upload(t, uploader, w.ref, w.data) }}
			w.files.UseDropper(files.NewDropper(r, w.blobs))
			if kind == "drawing" {
				err := w.files.WriteGenerated(ctx, owner, w.ref, w.data, func(files.RecordFiles) error { return errNotAdopted })
				if !errors.Is(err, errNotAdopted) {
					t.Fatal(err)
				}
			} else {
				r.checks++ // marking checks once too
				must(t, w.blobs.WriteBlob(ctx, w.ref.SHA256, w.ref.Size, bytes.NewReader(w.data)))
				must(t, w.files.DropWritten(ctx, []string{w.ref.SHA256}))
			}
			w.sweep(t, 0)
			w.wantUpload(t, kind)
		})
	}
}

func testUploadKeptPending(t *testing.T, s Store) {
	inBothStorages(t, s, "pending", func(t *testing.T, w *keptWorld) {
		must(t, s.Files().MarkDeletion(ctx, w.ref.SHA256))
		w.upload(t, uploader, w.ref, w.data)
		w.sweep(t, 0)
		w.wantUpload(t, "pending")
	})
}

func testUploadKeptGrantOnly(t *testing.T, s Store) {
	inBothStorages(t, s, "unused grant", func(t *testing.T, w *keptWorld) {
		_, err := w.files.PrepareUpload(ctx, uploader, []media.FileRef{w.ref})
		must(t, err)
		err = w.files.WriteGenerated(ctx, owner, w.ref, w.data, func(files.RecordFiles) error { return errNotAdopted })
		if !errors.Is(err, errNotAdopted) {
			t.Fatal(err)
		}
		w.clock.Advance(files.UploadGrantTTL + time.Second)
		w.sweep(t, 0)
		w.wantUpload(t, "no upload")
	})
}

func testUploadKeptExport(t *testing.T, s Store) {
	inBothStorages(t, s, "export", func(t *testing.T, w *keptWorld) {
		w.upload(t, owner, w.ref, w.data)
		id, _ := w.artifact(t, w.ref)
		var out bytes.Buffer
		in := fileshare.ExportFileInput{SenderName: "Alex"}
		ex, err := w.share(t, w.files).ExportTo(ctx, owner, id, in, &out)
		must(t, err)
		w.ref, w.data, w.blobs.sha = ex.File, out.Bytes(), ex.File.SHA256
		w.upload(t, uploader, w.ref, w.data)
		w.blobs.before = func() { t.Error("rewrote an existing export") }
		_, err = w.share(t, refusedFiles{w.files}).Export(ctx, owner, id, in)
		if !errors.Is(err, errNotAdopted) {
			t.Fatal(err)
		}
		w.wantUpload(t, "same export")
	})
}

func testUploadKeptImport(t *testing.T, s Store) {
	for _, when := range []string{"upload before", "upload before the write"} {
		inBothStorages(t, s, "import "+when, func(t *testing.T, w *keptWorld) {
			accounts, out := w.exportForImport(t)
			w.uploads(t)[when]()
			if when == "upload before" {
				w.blobs.before = func() { t.Error("rewrote existing import bytes") }
			}
			_, err := accounts.Import(ctx, owner, "", bytes.NewReader(out), int64(len(out)))
			must(t, err)
			w.wantUpload(t, when)
		})
	}
}
