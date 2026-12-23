package storetest

// fileWorld: the library and file services over one store, with file storage
// in memory, for the tests of what keeps a stored file and what deletes it.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// memBlobs is file storage in memory. After allow deletes it refuses more,
// unless allow is negative.
type memBlobs struct {
	mu     sync.Mutex
	objs   map[string]int64
	proofs map[string]string
	signed map[string]string
	allow  int
}

func (b *memBlobs) VerifiesHash() bool { return true }

func (b *memBlobs) PresignPut(_ context.Context, uploadID string, ref media.FileRef, _ time.Duration) (files.Upload, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.signed[ref.SHA256] = uploadID
	return files.Upload{SHA256: ref.SHA256}, nil
}

func (b *memBlobs) PresignGet(context.Context, string, string, string, time.Duration) (files.FileURL, error) {
	return files.FileURL{}, nil
}

func (b *memBlobs) Stat(_ context.Context, sha string) (int64, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n, ok := b.objs[sha]
	return n, ok, nil
}

func (b *memBlobs) UploadProof(_ context.Context, sha string) (int64, string, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n, ok := b.objs[sha]
	return n, b.proofs[sha], ok, nil
}

func (b *memBlobs) Delete(_ context.Context, sha string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.allow == 0 {
		return errors.New("storage is down")
	}
	b.allow--
	delete(b.objs, sha)
	return nil
}

// put stores ref's bytes through the upload signed last.
func (b *memBlobs) put(ref media.FileRef) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.objs[ref.SHA256], b.proofs[ref.SHA256] = ref.Size, b.signed[ref.SHA256]
}

// hookedFiles runs confirmed after each successful check that a caller's
// files are stored, before the caller's transaction starts.
type hookedFiles struct {
	*files.Service
	confirmed func()
}

func (h *hookedFiles) Confirm(ctx context.Context, o kernel.OwnerID, refs []media.FileRef) error {
	err := h.Service.Confirm(ctx, o, refs)
	if err == nil && len(refs) > 0 && h.confirmed != nil {
		h.confirmed()
	}
	return err
}

type fileWorld struct {
	s     Store
	clock *kernel.FakeClock
	blobs *memBlobs
	files *hookedFiles
	lib   *library.Service
}

func newFileWorld(s Store) *fileWorld {
	w := &fileWorld{s: s, clock: kernel.NewFakeClock(t0),
		blobs: &memBlobs{objs: map[string]int64{}, proofs: map[string]string{}, signed: map[string]string{}, allow: -1}}
	w.files = &hookedFiles{Service: files.NewService(s.Files(), w.blobs, w.clock)}
	w.lib = library.NewService(library.Deps{Store: s.Library(), Files: w.files, Renderer: plainText{}, Clock: w.clock,
		Publisher: eventlog.NewBus(0)})
	return w
}

// upload stores a new picture for o, up to the moment its use confirms it.
func (w *fileWorld) upload(t *testing.T, o kernel.OwnerID, name string) media.FileRef {
	t.Helper()
	sum := sha256.Sum256([]byte(name))
	ref := media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: 9, Type: media.TypePNG, Name: name + ".png"}
	_, err := w.files.PrepareUpload(ctx, o, []media.FileRef{ref})
	must(t, err)
	w.blobs.put(ref)
	return ref
}

// stored is upload by owner, confirmed: they have the file and nothing uses it.
func (w *fileWorld) stored(t *testing.T, name string) media.FileRef {
	t.Helper()
	ref := w.upload(t, owner, name)
	must(t, w.files.Confirm(ctx, owner, []media.FileRef{ref}))
	return ref
}

func (w *fileWorld) draft(t *testing.T, refs ...media.FileRef) string {
	t.Helper()
	d, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Plan", Body: "x", Files: refs})
	must(t, err)
	return d.ID
}

func (w *fileWorld) artifact(t *testing.T, refs ...media.FileRef) string {
	t.Helper()
	out, err := w.lib.Upload(ctx, owner, library.UploadArtifactInput{Title: "Files", Files: refs})
	must(t, err)
	return out.ArtifactID
}

// sweeps runs the hourly sweep twice: the first lets go of a file, the
// second deletes its bytes.
func (w *fileWorld) sweeps(t *testing.T) {
	t.Helper()
	for range 2 {
		_, err := w.lib.Sweep(ctx)
		must(t, err)
		w.clock.Advance(time.Hour)
	}
}

// forget is a sweep that finds the file unused: o's record goes, then the
// bytes.
func (w *fileWorld) forget(o kernel.OwnerID, sha string) error {
	return firstErr(
		w.s.Library().InTx(ctx, func(r library.Repo) error {
			return r.ForgetUnused(ctx, library.OwnedFile{Owner: o, SHA256: sha})
		}),
		w.files.DropUnused(ctx, []string{sha}))
}

func (w *fileWorld) recorded(t *testing.T, o kernel.OwnerID, ref media.FileRef) bool {
	t.Helper()
	_, err := w.s.Files().GetFile(ctx, o, ref.SHA256)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal(err)
	}
	return err == nil
}

func (w *fileWorld) hasBytes(ref media.FileRef) bool {
	_, ok, _ := w.blobs.Stat(ctx, ref.SHA256)
	return ok
}

func (w *fileWorld) wantKept(t *testing.T, o kernel.OwnerID, ref media.FileRef) {
	t.Helper()
	if rec, bytes := w.recorded(t, o, ref), w.hasBytes(ref); !rec || !bytes {
		t.Fatalf("%s is in use: record kept %v, bytes kept %v", ref.Name, rec, bytes)
	}
}

func (w *fileWorld) wantGone(t *testing.T, o kernel.OwnerID, ref media.FileRef) {
	t.Helper()
	if rec, bytes := w.recorded(t, o, ref), w.hasBytes(ref); rec || bytes {
		t.Fatalf("%s is unused: record kept %v, bytes kept %v", ref.Name, rec, bytes)
	}
}

func (w *fileWorld) wantPending(t *testing.T, n int) {
	t.Helper()
	pending, err := w.s.Library().PendingFiles(ctx, "", 100)
	must(t, err)
	if len(pending) != n {
		t.Fatalf("%d pending deletions, want %d", len(pending), n)
	}
}
