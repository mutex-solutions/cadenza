package storetest

// A save after the import's first check, before the transaction that writes its rows.

import (
	"bytes"
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type beforeImport struct {
	account.Archive
	save func()
}

func (a beforeImport) ImportRows(ctx context.Context, id kernel.OwnerID, check func(account.Repo) error, tables []account.Table) error {
	a.save()
	return a.Archive.ImportRows(ctx, id, check, tables)
}

func testImportLastPlace(t *testing.T, s Store) {
	w := newFileWorld(s)
	w.member(t)
	ref := w.uploaded(t, "old photo")
	w.artifact(t, ref)
	svc := w.accountsOver(&byteBlobs{objs: map[string]string{ref.SHA256: "old photo"}})
	var out bytes.Buffer
	must(t, svc.Export(ctx, owner, &out))
	must(t, svc.DeleteSelf(ctx, owner, "ana@example.com"))
	w.member(t)
	var draft string
	attempt := func(q account.Quota, save func()) {
		t.Helper()
		a := account.NewService(account.Deps{Store: s.Account(), Clock: w.clock, Archive: beforeImport{s.Archive(), save},
			Blobs: readBlobs{w.blobs}, Sweeper: files.NewDropper(s.Files(), w.blobs), Renderer: plainText{}, Config: account.Config{DefaultQuota: q}})
		_, err := a.Import(ctx, owner, "", bytes.NewReader(out.Bytes()), int64(out.Len()))
		if !kernel.Is(err, kernel.KindForbidden) {
			t.Fatalf("import with limit %+v: %v, file recorded: %v", q, err, w.recorded(t, ref))
		}
		w.wantGone(t, ref)
	}
	attempt(account.Quota{MaxArtifacts: 1}, func() {
		d, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Plan", Body: "keep"})
		must(t, err)
		draft = d.ID
	})
	attempt(account.Quota{MaxBytes: ref.Size}, func() { w.stored(t, "new photo") })
	u, err := svc.Usage(ctx, owner)
	must(t, err)
	kept, err := w.lib.Draft(ctx, owner, draft)
	must(t, err)
	if u.Artifacts != 1 || u.Bytes != ref.Size || kept.Body != "keep" {
		t.Errorf("after refusal: usage %+v, draft %+v", u, kept)
	}
}
