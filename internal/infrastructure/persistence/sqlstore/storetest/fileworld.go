package storetest

// fileWorld: the library and file services over one store, with file storage
// in memory, for the tests of what keeps a stored file.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// memBlobs is file storage in memory. It lists the deletes it was asked for.
type memBlobs struct {
	mu      sync.Mutex
	objs    map[string]int64
	proofs  map[string]string
	signed  map[string]string
	deleted []string
	// written is when each file's bytes arrived, by now.
	written map[string]time.Time
	now     func() time.Time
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

// ReadBlob: only sizes are kept, so there are no bytes to read.
func (b *memBlobs) ReadBlob(_ context.Context, sha string) (io.ReadCloser, error) {
	return nil, kernel.NotFound("file %s is not stored", sha)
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
	b.deleted = append(b.deleted, sha)
	delete(b.objs, sha)
	return nil
}

// put stores a file's bytes through the upload signed last for it.
func (b *memBlobs) put(ref media.FileRef) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.objs[ref.SHA256], b.proofs[ref.SHA256] = ref.Size, b.signed[ref.SHA256]
	if b.now != nil {
		b.written[ref.SHA256] = b.now()
	}
}

type fileWorld struct {
	s     Store
	clock *kernel.FakeClock
	blobs *memBlobs
	files *files.Service
	lib   *library.Service
}

func newFileWorld(s Store) *fileWorld {
	haveAccount(s, owner)
	w := &fileWorld{s: s, clock: kernel.NewFakeClock(t0),
		blobs: &memBlobs{objs: map[string]int64{}, proofs: map[string]string{}, signed: map[string]string{}}}
	w.blobs.written, w.blobs.now = map[string]time.Time{}, w.clock.Now
	w.files = files.NewService(s.Files(), w.blobs, w.clock)
	w.lib = w.library(w.files)
	return w
}

// haveAccount makes id an account unless it is one: only an account that is
// there stores something new.
func haveAccount(s Store, id kernel.OwnerID) {
	_, err := s.Account().GetAccount(ctx, id)
	if kernel.Is(err, kernel.KindNotFound) {
		a := &account.Account{ID: id, Role: account.RoleMember, CreatedAt: t0}
		if id == owner {
			a.Email = "ana@example.com"
		}
		err = s.Account().CreateAccount(ctx, a)
	}
	if err != nil {
		panic(err)
	}
}

func (w *fileWorld) library(f library.Files) *library.Service {
	return library.NewService(library.Deps{Store: w.s.Library(), Files: f, Renderer: plainText{}, Clock: w.clock,
		Publisher: eventlog.NewBus(0)})
}

// accounts exports and imports through a, sharing the world's file locks.
func (w *fileWorld) accounts(a account.Archive) *account.Service {
	b := readBlobs{w.blobs}
	d := files.NewDropper(w.s.Files(), b)
	w.files.UseDropper(d)
	return account.NewService(account.Deps{Store: w.s.Account(), Clock: w.clock, Archive: a, Blobs: b, Sweeper: d, Renderer: plainText{}})
}

// picture is a picture no one has stored.
func picture(name string) media.FileRef {
	sum := sha256.Sum256([]byte(name))
	return media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: 9, Type: media.TypePNG, Name: name + ".png"}
}

// uploaded stores a picture's bytes for owner, not yet confirmed by a use.
func (w *fileWorld) uploaded(t *testing.T, name string) media.FileRef {
	t.Helper()
	ref := picture(name)
	_, err := w.files.PrepareUpload(ctx, owner, []media.FileRef{ref})
	must(t, err)
	w.blobs.put(ref)
	return ref
}

// stored is uploaded and confirmed: owner has the file and nothing uses it.
func (w *fileWorld) stored(t *testing.T, name string) media.FileRef {
	t.Helper()
	ref := w.uploaded(t, name)
	must(t, w.files.Confirm(ctx, owner, []media.FileRef{ref}))
	return ref
}

// artifact publishes refs and returns the artifact's id and its version's.
func (w *fileWorld) artifact(t *testing.T, refs ...media.FileRef) (id, postID string) {
	t.Helper()
	out, err := w.lib.Upload(ctx, owner, library.UploadArtifactInput{Title: "Files", Files: refs})
	must(t, err)
	posts, err := w.s.Library().ListPosts(ctx, owner, out.ArtifactID)
	must(t, err)
	return out.ArtifactID, posts[0].ID
}

func (w *fileWorld) recorded(t *testing.T, ref media.FileRef) bool {
	t.Helper()
	_, err := w.s.Files().GetFile(ctx, owner, ref.SHA256)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal(err)
	}
	return err == nil
}

// canvas publishes a canvas with one file and leaves a draft of it that has
// only the other.
func (w *fileWorld) canvas(t *testing.T, posted, drafted media.FileRef) (id, draftID string) {
	t.Helper()
	d, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Notes", Body: "v1", Files: []media.FileRef{posted}})
	must(t, err)
	out, err := w.lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	d, err = w.lib.SaveDraft(ctx, owner, library.DraftInput{ArtifactID: out.ArtifactID, Title: "Notes", Body: "v2",
		Files: []media.FileRef{drafted}})
	must(t, err)
	return out.ArtifactID, d.ID
}

// sweep runs the hourly sweep and wants it to purge n artifacts.
func (w *fileWorld) sweep(t *testing.T, n int) {
	t.Helper()
	res, err := w.lib.Sweep(ctx)
	must(t, err)
	if want := (library.SweepResult{Purged: n}); res != want {
		t.Fatalf("sweep did %+v, want %+v", res, want)
	}
}

func (w *fileWorld) wantGone(t *testing.T, refs ...media.FileRef) {
	t.Helper()
	for _, ref := range refs {
		_, bytes, err := w.blobs.Stat(ctx, ref.SHA256)
		must(t, err)
		if rec := w.recorded(t, ref); rec || bytes {
			t.Fatalf("nothing uses %s: record left %v, bytes left %v", ref.Name, rec, bytes)
		}
	}
}

func (w *fileWorld) wantKept(t *testing.T, refs ...media.FileRef) {
	t.Helper()
	for _, ref := range refs {
		_, bytes, err := w.blobs.Stat(ctx, ref.SHA256)
		must(t, err)
		if rec := w.recorded(t, ref); !rec || !bytes {
			t.Fatalf("%s is in use: record kept %v, bytes kept %v", ref.Name, rec, bytes)
		}
	}
}
