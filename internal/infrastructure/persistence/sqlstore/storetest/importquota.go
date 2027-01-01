package storetest

// A save after the import's first check, before the transaction that writes its rows.

import (
	"bytes"
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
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
	attempt(account.Quota{MaxBytes: ref.Size}, func() {
		_, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{ID: draft, Title: "Plan", Body: "keep", Files: []media.FileRef{w.stored(t, "new photo")}})
		must(t, err)
	})
	u, err := svc.Usage(ctx, owner)
	must(t, err)
	kept, err := w.lib.Draft(ctx, owner, draft)
	must(t, err)
	if u.Artifacts != 1 || u.Bytes != ref.Size || kept.Body != "keep" {
		t.Errorf("after refusal: usage %+v, draft %+v", u, kept)
	}
}

// askedRoom says when an import wants the account's room, and holds what is
// true while it has it.
type askedRoom struct {
	*files.Dropper
	asked chan struct{}
	held  bool
}

func (r *askedRoom) LockRoom(id kernel.OwnerID) func() {
	close(r.asked)
	unlock := r.Dropper.LockRoom(id)
	r.held = true
	return func() {
		r.held = false
		unlock()
	}
}

// heldImport checks that the import has the room from before its transaction
// until that is committed.
type heldImport struct {
	account.Archive
	t    *testing.T
	room *askedRoom
}

func (a heldImport) ImportRows(ctx context.Context, id kernel.OwnerID, check func(account.Repo) error, tables []account.Table) error {
	before := a.room.held
	err := a.Archive.ImportRows(ctx, id, check, tables)
	if !before || !a.room.held {
		a.t.Error("the import adds its rows without holding the account's room")
	}
	return err
}

// afterRoom runs then between the check of an upload's room and its record.
type afterRoom struct {
	*account.Service
	then func()
}

func (q *afterRoom) AllowAfter(ctx context.Context, id kernel.OwnerID, before, add int64) error {
	err := q.Service.AllowAfter(ctx, id, before, add)
	if then := q.then; then != nil && err == nil {
		q.then = nil
		then()
	}
	return err
}

// An import that comes between an upload's check of the storage limit and its
// record, on another connection, waits for it: only one gets the last room.
func testImportAndUploadShareRoom(t *testing.T, s Store) {
	w := newFileWorld(s)
	w.member(t)
	ref := w.uploaded(t, "old photo")
	w.artifact(t, ref)
	old := w.accountsOver(&byteBlobs{objs: map[string]string{ref.SHA256: "old photo"}})
	var out bytes.Buffer
	must(t, old.Export(ctx, owner, &out))
	must(t, old.DeleteSelf(ctx, owner, "ana@example.com"))
	w.member(t)

	room := &askedRoom{Dropper: files.NewDropper(s.Files(), w.blobs), asked: make(chan struct{})}
	svc := account.NewService(account.Deps{Store: s.Account(), Clock: w.clock, Archive: heldImport{s.Archive(), t, room},
		Blobs: readBlobs{w.blobs}, Sweeper: room, Renderer: plainText{}, Config: account.Config{DefaultQuota: account.Quota{MaxBytes: ref.Size}}})
	quota := &afterRoom{Service: svc}
	w.files.UseDropper(room.Dropper)
	w.files.UseQuota(quota)
	photo := w.uploaded(t, "new photo")

	imported := make(chan error, 1)
	quota.then = func() {
		done := make(chan struct{})
		go func() {
			defer close(done)
			_, err := svc.Import(ctx, owner, "", bytes.NewReader(out.Bytes()), int64(out.Len()))
			imported <- err
		}()
		select {
		case <-room.asked:
		case <-done:
		}
	}
	must(t, w.files.Confirm(ctx, owner, []media.FileRef{photo}))
	if err := <-imported; !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("an import beside an upload that took the last room: %v, want it refused", err)
	}
	w.artifact(t, photo)
	u, err := svc.Usage(ctx, owner)
	must(t, err)
	if u.Bytes != ref.Size {
		t.Errorf("the account stores %d bytes, its limit is %d", u.Bytes, ref.Size)
	}
}
