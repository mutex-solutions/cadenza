package storetest

// Deletes S3 carries out late, through the real S3 client: the file may have
// been uploaded again by then.

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/s3"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// lateS3 is an S3 that keeps deletes for later or loses its answers to them.
type lateS3 struct {
	mu      sync.Mutex
	objects map[string][]byte
	proofs  map[string]string
	hold    int      // deletes to answer with an error and carry out only in land
	lose    int      // deletes to carry out at once and answer with an error
	refuse  bool     // answer deletes with 403
	held    []string // the keys of the held ones
	deletes int
}

func (f *lateS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := r.URL.Path
	switch r.Method {
	case http.MethodPut:
		if _, ok := f.objects[key]; ok && r.Header.Get("If-None-Match") == "*" {
			_, _ = io.Copy(io.Discard, r.Body)
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		f.objects[key], _ = io.ReadAll(r.Body)
		f.proofs[key] = r.Header.Get("X-Amz-Meta-Upload-Id")
	case http.MethodDelete:
		f.deletes++
		switch {
		case f.refuse:
			w.WriteHeader(http.StatusForbidden)
		case f.hold > 0:
			f.hold--
			f.held = append(f.held, key)
			w.WriteHeader(http.StatusInternalServerError)
		case f.lose > 0:
			f.lose--
			delete(f.objects, key)
			w.WriteHeader(http.StatusInternalServerError)
		default:
			delete(f.objects, key)
			w.WriteHeader(http.StatusNoContent)
		}
	default:
		b, ok := f.objects[key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("X-Amz-Meta-Upload-Id", f.proofs[key])
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		if r.Method == http.MethodGet {
			_, _ = w.Write(b)
		}
	}
}

// land carries out the held deletes, each twice.
func (f *lateS3) land() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, key := range append(f.held, f.held...) {
		delete(f.objects, key)
	}
	f.held = nil
}

type lateWorld struct {
	*fileWorld
	s3      *lateS3
	store   *s3.Store
	dropper *files.Dropper
	ref     media.FileRef
}

var lateBytes = []byte("late bytes")

// newLateWorld has the bytes of one upload nothing uses; drop deletes them.
func newLateWorld(t *testing.T, s Store) *lateWorld {
	t.Helper()
	return newLateWorldWith(t, s, s3.ChecksumSHA256)
}

func newLateWorldWith(t *testing.T, s Store, checksum string) *lateWorld {
	t.Helper()
	w := &lateWorld{fileWorld: newFileWorld(s), ref: picture(string(lateBytes))}
	w.ref.Size = int64(len(lateBytes))
	w.s3 = &lateS3{objects: map[string][]byte{}, proofs: map[string]string{}}
	srv := httptest.NewServer(w.s3)
	t.Cleanup(srv.Close)
	var err error
	w.store, err = s3.New(s3.Config{Endpoint: srv.URL, Region: "us-east-1", Bucket: "b", AccessKey: "a", SecretKey: "s", ChecksumMode: checksum})
	must(t, err)
	w.restart()
	w.put(t)
	// Only an abandoned upload is eligible for deletion.
	w.clock.Advance(files.UploadGrantTTL + time.Second)
	return w
}

// restart is a server started now on the same database and bucket.
func (w *lateWorld) restart() {
	w.dropper = files.NewDropper(w.s.Files(), w.store)
	w.files = files.NewService(w.s.Files(), w.store, w.clock)
	w.files.UseDropper(w.dropper)
	w.lib = w.library(w.files)
}

// upload is put and the use that records the file.
func (w *lateWorld) upload(t *testing.T) error {
	t.Helper()
	w.put(t)
	return w.files.Confirm(ctx, owner, []media.FileRef{w.ref})
}

// put sends the file through a signed link.
func (w *lateWorld) put(t *testing.T) {
	t.Helper()
	out, err := w.files.PrepareUpload(ctx, owner, []media.FileRef{w.ref})
	must(t, err)
	for _, up := range out.Uploads {
		req, err := http.NewRequestWithContext(ctx, up.Method, up.URL, bytes.NewReader(lateBytes))
		must(t, err)
		for k, v := range up.Headers {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		must(t, err)
		must(t, res.Body.Close())
	}
}

// removed publishes the file, removes that and waits until it is due.
func (w *lateWorld) removed(t *testing.T) {
	t.Helper()
	id, _ := w.artifact(t, w.ref)
	must(t, w.lib.Delete(ctx, owner, id))
	w.clock.Advance(library.DeleteGrace + time.Hour)
}

// wantWait fails unless the file is refused for now and not recorded.
func (w *lateWorld) wantWait(t *testing.T, what string, err error) {
	t.Helper()
	if !kernel.Is(err, kernel.KindUnavailable) {
		t.Errorf("%s while a delete may still land: %v, want it refused for now", what, err)
	}
	if w.recorded(t, w.ref) {
		t.Errorf("%s was recorded while a delete may still land", what)
	}
}

// wantSafe lands every held delete: a recorded file must keep its bytes.
func (w *lateWorld) wantSafe(t *testing.T) {
	t.Helper()
	w.s3.land()
	_, stored, err := w.store.Stat(ctx, w.ref.SHA256)
	must(t, err)
	if w.recorded(t, w.ref) && !stored {
		t.Fatal("a late delete took the bytes of a file in use")
	}
}

func (w *lateWorld) pending(t *testing.T) bool {
	t.Helper()
	p, err := w.s.Files().DeletionPending(ctx, w.ref.SHA256)
	must(t, err)
	return p
}

func (w *lateWorld) drop() error { return w.dropper.DropUnused(ctx, []string{w.ref.SHA256}) }

func lateS3Tests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"LateS3DeleteSentOnce":        testLateS3SentOnce,
		"LateS3DeleteAnsweredRetry":   testLateS3AnsweredRetry,
		"LateS3DeleteSweep":           testLateS3Sweep,
		"LateS3DeleteRestart":         testLateS3Restart,
		"LateS3DeleteServerWrites":    testLateS3ServerWrites,
		"LateS3DeleteLostAnswer":      testLateS3LostAnswer,
		"LateS3DeleteRefusedDelete":   testLateS3Refused,
		"LateS3DeleteAnsweredAtStart": testLateS3AnsweredAtStart,
		"LateS3DeleteSpareKey":        testLateS3SpareKey,
		"LateS3DeleteFileInUse":       testLateS3FileInUse,
		"LateS3DeleteNeverSent":       testLateS3NeverSent,
		"LateS3DeleteSentThenNamed":   testLateS3SentThenNamed,
	}
}

// A delete stalls. A second try by the client itself would be
// answered, and the first would take the bytes uploaded next.
func testLateS3SentOnce(t *testing.T, s Store) {
	w := newLateWorld(t, s)
	w.s3.hold = 1
	dropErr := w.drop()
	uploadErr := w.upload(t)
	w.wantSafe(t)
	if dropErr == nil || w.s3.deletes != 1 || !w.pending(t) {
		t.Errorf("the drop: %v, %d deletes sent, noted %v; want an error, one delete and a note", dropErr, w.s3.deletes, w.pending(t))
	}
	w.wantWait(t, "an upload", uploadErr)
}

// A later delete is answered soon after: the note stays and an upload waits
// until the first can't land any more.
func testLateS3AnsweredRetry(t *testing.T, s Store) {
	w := newLateWorld(t, s)
	w.s3.hold = 1
	if err := w.drop(); err == nil {
		t.Fatal("the held delete was answered")
	}
	w.clock.Advance(10 * time.Minute)
	must(t, w.drop())
	uploadErr := w.upload(t)
	noted := w.pending(t)
	w.wantSafe(t)
	w.wantWait(t, "an upload", uploadErr)
	if !noted {
		t.Error("the note went while the first delete may still land")
	}
	w.clock.Advance(time.Hour)
	must(t, w.upload(t))
	must(t, w.drop())
	w.wantSafe(t)
	w.removed(t)
	w.sweep(t, 1)
	if len(w.s3.objects) != 0 || w.pending(t) {
		t.Errorf("after the last delete: %d objects, noted %v", len(w.s3.objects), w.pending(t))
	}
}

// One sweep tries a purged file twice, so the answered try follows the held
// one at once.
func testLateS3Sweep(t *testing.T, s Store) {
	w := newLateWorld(t, s)
	must(t, w.upload(t))
	w.removed(t)
	w.s3.hold = 1
	if _, err := w.lib.Sweep(ctx); err == nil {
		t.Fatal("the held delete was answered")
	}
	uploadErr := w.upload(t)
	w.wantSafe(t)
	w.wantWait(t, "an upload after the sweep", uploadErr)
}

// A server that starts again doesn't know when a noted delete was sent.
func testLateS3Restart(t *testing.T, s Store) {
	w := newLateWorld(t, s)
	w.s3.hold = 1
	if err := w.drop(); err == nil {
		t.Fatal("the held delete was answered")
	}
	w.restart()
	must(t, w.drop())
	uploadErr := w.upload(t)
	w.wantSafe(t)
	w.wantWait(t, "an upload after a restart", uploadErr)
	w.clock.Advance(time.Hour)
	must(t, w.upload(t))
}

// Files the server writes itself wait too: an import, an opened .cadenza file
// and a made drawing.
func testLateS3ServerWrites(t *testing.T, s Store) {
	w := newLateWorld(t, s)
	haveAccount(s, owner)
	accounts := account.NewService(account.Deps{Store: s.Account(), Clock: w.clock, Archive: s.Archive(), Blobs: w.store, Sweeper: w.dropper, Renderer: plainText{}})
	must(t, w.upload(t))
	id, _ := w.artifact(t, w.ref)
	var export bytes.Buffer
	must(t, accounts.Export(ctx, owner, &export))
	must(t, w.lib.Delete(ctx, owner, id))
	w.clock.Advance(library.DeleteGrace + time.Hour)
	w.s3.hold = 2
	if _, err := w.lib.Sweep(ctx); err == nil {
		t.Fatal("the held delete was answered")
	}
	must(t, w.store.WriteBlob(ctx, w.ref.SHA256, w.ref.Size, bytes.NewReader(lateBytes)))
	w.wantWait(t, "an opened file", w.files.Adopt(ctx, owner, []media.FileRef{w.ref}))
	w.wantWait(t, "a drawing", w.files.WriteGenerated(ctx, owner, w.ref, lateBytes, func(record files.RecordFiles) error {
		return record(ctx, s.Files())
	}))
	_, err := accounts.Import(ctx, owner, "", bytes.NewReader(export.Bytes()), int64(export.Len()))
	w.wantWait(t, "an import", err)
	w.wantSafe(t)
}

// The answer is lost: the note stays, and the next sweep clears it.
func testLateS3LostAnswer(t *testing.T, s Store) {
	w := newLateWorld(t, s)
	w.s3.lose = 1
	if err := w.drop(); err == nil || !w.pending(t) {
		t.Fatalf("a delete without an answer: %v, noted %v", err, w.pending(t))
	}
	w.clock.Advance(time.Hour)
	must(t, w.drop())
	if w.pending(t) {
		t.Error("an answered delete an hour later left the note")
	}
	must(t, w.upload(t))
}

// S3 said no, so nothing can land and an upload needn't wait.
func testLateS3Refused(t *testing.T, s Store) {
	w := newLateWorld(t, s)
	w.s3.refuse = true
	if err := w.drop(); err == nil || !strings.Contains(err.Error(), "deleting object failed") || !w.pending(t) {
		t.Fatalf("a refused delete: %v, noted %v", err, w.pending(t))
	}
	must(t, w.upload(t))
}

// A delete that is answered at once holds up nothing, right after a start too.
func testLateS3AnsweredAtStart(t *testing.T, s Store) {
	w := newLateWorld(t, s)
	w.restart()
	must(t, w.drop())
	if w.pending(t) {
		t.Error("an answered delete left its note")
	}
	must(t, w.upload(t))
}

// A store that checks no hashes gets the upload at a spare key while the old
// bytes are still there. It waits too, and needs no second upload afterwards.
func testLateS3SpareKey(t *testing.T, s Store) {
	w := newLateWorldWith(t, s, s3.ChecksumNone)
	w.s3.hold = 1
	if err := w.drop(); err == nil {
		t.Fatal("the held delete was answered")
	}
	w.wantWait(t, "an upload to a spare key", w.upload(t))
	w.clock.Advance(time.Hour)
	must(t, w.files.Confirm(ctx, owner, []media.FileRef{w.ref}))
}

// A note left on a file in use holds up nobody else who adds that file.
func testLateS3FileInUse(t *testing.T, s Store) {
	w := newLateWorld(t, s)
	must(t, w.upload(t))
	must(t, s.Files().MarkDeletion(ctx, w.ref.SHA256))
	w.restart()
	must(t, w.files.Adopt(ctx, peer, []media.FileRef{w.ref}))
}

// A file that a text still names is kept, so no delete of it was ever sent:
// after a restart it holds up nobody who adds that file.
func testLateS3NeverSent(t *testing.T, s Store) {
	w := newLateWorld(t, s)
	_, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Notes", Body: "see " + w.ref.SHA256})
	must(t, err)
	must(t, w.drop())
	if w.s3.deletes != 0 {
		t.Fatalf("%d deletes were sent for a file a text names", w.s3.deletes)
	}
	w.restart()
	if err := w.upload(t); err != nil {
		t.Errorf("an upload after a restart, of a file no delete was sent for: %v", err)
	}
}

// A delete was sent, and then a text names the file: it waits as before, also
// after a restart, until that delete can't land any more. Then the note goes.
func testLateS3SentThenNamed(t *testing.T, s Store) {
	w := newLateWorld(t, s)
	w.s3.hold = 1
	if err := w.drop(); err == nil {
		t.Fatal("the held delete was answered")
	}
	_, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Notes", Body: "see " + w.ref.SHA256})
	must(t, err)
	must(t, w.drop())
	w.wantWait(t, "an upload", w.upload(t))
	w.restart()
	must(t, w.drop())
	uploadErr := w.upload(t)
	w.wantSafe(t)
	w.wantWait(t, "an upload after a restart", uploadErr)
	w.clock.Advance(time.Hour)
	must(t, w.drop())
	if w.pending(t) || w.s3.deletes != 1 {
		t.Errorf("a file a text names, an hour later: noted %v, %d deletes sent; want no note and one delete", w.pending(t), w.s3.deletes)
	}
	must(t, w.upload(t))
}
