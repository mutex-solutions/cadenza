package storetest

// Opening a .cadenza file or importing an export that fails removes only bytes
// it stored itself: what somebody else is uploading stays. Through the real
// disk and S3 stores.

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/s3"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
)

func uploadKeptTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"UploadKeptDamagedOpen":   testUploadKeptDamagedOpen,
		"UploadKeptFailedOpen":    testUploadKeptFailedOpen,
		"UploadKeptConsoleOpen":   testUploadKeptConsoleOpen,
		"UploadKeptDamagedImport": testUploadKeptDamagedImport,
		"UploadKeptAtDelete":      testUploadKeptAtDelete,
		"UploadKeptPending":       testUploadKeptPending,
		"UploadKeptExport":        testUploadKeptExport,
		"UploadKeptImport":        testUploadKeptImport,
		"UploadKeptGrantOnly":     testUploadKeptGrantOnly,
		"UploadKeptGenerated":     testUploadKeptGenerated,
	}
}

// uploader is somebody else, who uploads a file and has not used it yet.
const uploader = kernel.OwnerID("o_uploader")

// writableBlobs is file storage that runs before and after once around the write
// of the file sha.
type writableBlobs interface {
	files.BlobStore
	WriteBlob(ctx context.Context, sha256 string, size int64, r io.Reader) error
}

type aroundWrite struct {
	writableBlobs
	sha           string
	before, after func()
	deletes       int // of the file sha
}

func (a *aroundWrite) Delete(c context.Context, sha string) error {
	if sha == a.sha {
		a.deletes++
	}
	return a.writableBlobs.Delete(c, sha)
}

func (a *aroundWrite) WriteBlob(c context.Context, sha string, size int64, r io.Reader) error {
	if sha != a.sha {
		return a.writableBlobs.WriteBlob(c, sha, size, r)
	}
	a.before()
	err := a.writableBlobs.WriteBlob(c, sha, size, r)
	a.after()
	return err
}

// refusedFiles fails the opening of a file once its bytes are stored.
type refusedFiles struct{ *files.Service }

var errNotAdopted = errors.New("refused after its files were stored")

func (refusedFiles) Adopt(context.Context, kernel.OwnerID, []media.FileRef) error {
	return errNotAdopted
}

func (refusedFiles) AdoptWith(context.Context, kernel.OwnerID, []media.FileRef, int64, func(files.RecordFiles) error) error {
	return errNotAdopted
}

type keptWorld struct {
	*fileWorld
	blobs *aroundWrite
	data  []byte
	ref   media.FileRef
}

// inBothStorages runs test on a world over disk storage and one over S3.
func inBothStorages(t *testing.T, s Store, data string, test func(*testing.T, *keptWorld)) {
	t.Helper()
	disk := func(t *testing.T, w *fileWorld) writableBlobs {
		mux := http.NewServeMux()
		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)
		b, err := diskblob.New(diskblob.Config{Dir: t.TempDir(), BaseURL: srv.URL, Secret: bytes.Repeat([]byte("k"), diskblob.MinSecretBytes), Clock: w.clock})
		must(t, err)
		mux.Handle(diskblob.PathPrefix, b.Handler())
		return b
	}
	bucket := func(t *testing.T, _ *fileWorld) writableBlobs {
		srv := httptest.NewServer(&lateS3{objects: map[string][]byte{}, proofs: map[string]string{}})
		t.Cleanup(srv.Close)
		b, err := s3.New(s3.Config{Endpoint: srv.URL, Region: "us-east-1", Bucket: "b", AccessKey: "a", SecretKey: "s"})
		must(t, err)
		return b
	}
	for name, open := range map[string]func(*testing.T, *fileWorld) writableBlobs{"disk": disk, "S3": bucket} {
		t.Run(name, func(t *testing.T) {
			w := &keptWorld{fileWorld: newFileWorld(s), data: []byte(data + " on " + name)}
			haveAccount(s, uploader)
			w.ref = w.refOf("plan.bin", w.data)
			w.blobs = &aroundWrite{writableBlobs: open(t, w.fileWorld), sha: w.ref.SHA256, before: func() {}, after: func() {}}
			w.files = files.NewService(s.Files(), w.blobs, w.clock)
			w.lib = w.library(w.files)
			test(t, w)
		})
	}
}

func (w *keptWorld) refOf(name string, data []byte) media.FileRef {
	ref := picture(string(data))
	ref.Name, ref.Type, ref.Size = name, media.TypeOctetStream, int64(len(data))
	return ref
}

// upload sends the file through a link signed for who, without using it.
func (w *keptWorld) upload(t *testing.T, who kernel.OwnerID, ref media.FileRef, data []byte) {
	t.Helper()
	out, err := w.files.PrepareUpload(ctx, who, []media.FileRef{ref})
	must(t, err)
	for _, up := range out.Uploads {
		req, err := http.NewRequestWithContext(ctx, up.Method, up.URL, bytes.NewReader(data))
		must(t, err)
		for k, v := range up.Headers {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		must(t, err)
		must(t, res.Body.Close())
		if res.StatusCode != http.StatusOK {
			t.Fatalf("the upload was answered with %d", res.StatusCode)
		}
	}
}

// uploads returns the moments somebody else's upload of the file can arrive
// at, each as what arranges it.
func (w *keptWorld) uploads(t *testing.T) map[string]func() {
	up := func() { w.upload(t, uploader, w.ref, w.data) }
	return map[string]func(){
		"no upload":               func() {},
		"upload before":           up,
		"upload before the write": func() { w.blobs.before = up },
		"upload after the write":  func() { w.blobs.after = up },
	}
}

// wantUpload fails unless the bytes of the upload are there, or without one
// nothing is, and no file waits for its deletion. The uploader can use the file at once.
func (w *keptWorld) wantUpload(t *testing.T, when string) {
	t.Helper()
	_, stored, err := w.blobs.Stat(ctx, w.ref.SHA256)
	must(t, err)
	if want := when != "no upload"; stored != want {
		t.Errorf("%s: the bytes are stored: %v, want %v", when, stored, want)
	}
	pending, err := w.s.Files().DeletionPending(ctx, w.ref.SHA256)
	must(t, err)
	if pending {
		t.Errorf("%s: the file is still marked for deletion", when)
	}
	if when == "no upload" {
		return
	}
	if same, err := files.StoredBytes(ctx, w.blobs.ReadBlob, w.ref.SHA256, w.ref.Size); err != nil || !same {
		t.Errorf("%s: stored bytes do not match the upload: %v", when, err)
	}
	if err := w.files.Confirm(ctx, uploader, []media.FileRef{w.ref}); err != nil {
		t.Errorf("%s: the uploader can't use the file: %v", when, err)
	}
}

// wantNoDelete fails when storage was asked to delete the file: a refused write
// stored nothing, so there is nothing to take away.
func (w *keptWorld) wantNoDelete(t *testing.T, when string) {
	t.Helper()
	if w.blobs.deletes != 0 {
		t.Errorf("%s: %d deletes sent for a file that was never stored", when, w.blobs.deletes)
	}
}

// share opens files with f as the files service.
func (w *keptWorld) share(t *testing.T, f fileshare.Files) *fileshare.Service {
	return fileshare.NewService(fileshare.Deps{Library: w.lib, Files: f, Blobs: w.blobs, Settings: w.s.Settings(), Clock: w.clock,
		Key: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, 32)), TempDir: t.TempDir()})
}

// parcel is a .cadenza file with the world's file in it.
func (w *keptWorld) parcel(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	m := cadenzafile.Manifest{CreatedAt: 1, Sender: cadenzafile.Sender{Name: "Alex Le"},
		Artifact: cadenzafile.Artifact{ID: "t_1", Title: "Plan", Kind: "upload", Version: 1, Files: []media.FileRef{w.ref}}}
	must(t, cadenzafile.Write(ctx, &out, m, cadenzafile.Content{}, ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32)),
		func(context.Context, string) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(w.data)), nil
		}))
	return out.Bytes()
}

// damages are the ways the bytes in a ZIP file can be wrong.
var damages = map[string]func(h *zip.FileHeader, data []byte) []byte{
	"wrong bytes": func(_ *zip.FileHeader, data []byte) []byte { return bytes.ToUpper(data) },
	"too long":    func(_ *zip.FileHeader, data []byte) []byte { return append(bytes.Clone(data), "more"...) },
	"cut short":   func(_ *zip.FileHeader, data []byte) []byte { return data[:len(data)/2] },
}

// damaged is the ZIP file with the entry of sha spoiled; its listed size stays.
func damaged(t *testing.T, file []byte, sha string, spoil func(*zip.FileHeader, []byte) []byte) []byte {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	must(t, err)
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, e := range r.File {
		if e.Name != "files/"+sha {
			must(t, z.Copy(e))
			continue
		}
		rc, err := e.Open()
		must(t, err)
		data, err := io.ReadAll(rc)
		must(t, err)
		h := &zip.FileHeader{Name: e.Name, Method: zip.Store, UncompressedSize64: e.UncompressedSize64}
		data = spoil(h, data)
		h.CompressedSize64 = uint64(len(data))
		to, err := z.CreateRaw(h)
		must(t, err)
		_, err = to.Write(data)
		must(t, err)
	}
	must(t, z.Close())
	return out.Bytes()
}

// open opens the .cadenza file as owner, who uploaded it.
func (w *keptWorld) open(t *testing.T, f fileshare.Files, file []byte) error {
	t.Helper()
	ref := w.refOf("in.cadenza", file)
	w.upload(t, owner, ref, file)
	must(t, w.files.Confirm(ctx, owner, []media.FileRef{ref}))
	_, err := w.share(t, f).Open(ctx, owner, fileshare.OpenFileInput{File: ref, Accept: true})
	return err
}

// A damaged file in a .cadenza file is refused before any of it is stored.
func testUploadKeptDamagedOpen(t *testing.T, s Store) {
	for how, spoil := range damages {
		t.Run(how, func(t *testing.T) {
			for _, when := range []string{"no upload", "upload before", "upload before the write", "upload after the write"} {
				inBothStorages(t, s, how+", "+when, func(t *testing.T, w *keptWorld) {
					file := damaged(t, w.parcel(t), w.ref.SHA256, spoil)
					w.uploads(t)[when]()
					if err := w.open(t, w.files, file); !kernel.Is(err, kernel.KindInvalid) || err.Error() != "a file isn't in this .cadenza" {
						t.Fatalf("%s: %v, want the damage named", when, err)
					}
					w.wantNoDelete(t, when)
					w.wantUpload(t, when)
				})
			}
		})
	}
}

// A good .cadenza file that fails after its files were stored takes its own
// bytes away again.
func testUploadKeptFailedOpen(t *testing.T, s Store) {
	for _, when := range []string{"no upload", "upload before", "upload before the write", "upload after the write"} {
		inBothStorages(t, s, "good, "+when, func(t *testing.T, w *keptWorld) {
			file := w.parcel(t)
			w.uploads(t)[when]()
			if err := w.open(t, refusedFiles{w.files}, file); !errors.Is(err, errNotAdopted) {
				t.Fatalf("%s: %v", when, err)
			}
			w.wantUpload(t, when)
		})
	}
}

// The same for a .cadenza file opened on the server's console, which is itself
// stored first.
func testUploadKeptConsoleOpen(t *testing.T, s Store) {
	for _, when := range []string{"no upload", "upload before", "upload before the write", "upload after the write"} {
		inBothStorages(t, s, "console, "+when, func(t *testing.T, w *keptWorld) {
			w.uploads(t)[when]()
			path := filepath.Join(t.TempDir(), "in.cadenza")
			must(t, os.WriteFile(path, w.data, 0o600))
			if _, err := w.share(t, refusedFiles{w.files}).OpenPath(ctx, owner, path, fileshare.OpenFileInput{Accept: true}); !errors.Is(err, errNotAdopted) {
				t.Fatalf("%s: %v", when, err)
			}
			w.wantUpload(t, when)
		})
	}
}

func (w *keptWorld) exportForImport(t *testing.T) (*account.Service, []byte) {
	t.Helper()
	dropper := files.NewDropper(w.s.Files(), w.blobs)
	w.files.UseDropper(dropper)
	accounts := account.NewService(account.Deps{Store: w.s.Account(), Clock: w.clock, Archive: w.s.Archive(), Blobs: w.blobs, Sweeper: dropper, Renderer: plainText{}})
	w.upload(t, owner, w.ref, w.data)
	w.artifact(t, w.ref)
	var export bytes.Buffer
	must(t, accounts.Export(ctx, owner, &export))
	must(t, accounts.DeleteSelf(ctx, owner, "ana@example.com"))
	w.member(t)
	return accounts, export.Bytes()
}

// An import of a damaged export, the same way.
func testUploadKeptDamagedImport(t *testing.T, s Store) {
	for how, spoil := range damages {
		for _, when := range []string{"no upload", "upload before the write", "upload after the write"} {
			inBothStorages(t, s, "import, "+how+", "+when, func(t *testing.T, w *keptWorld) {
				accounts, export := w.exportForImport(t)
				file := damaged(t, export, w.ref.SHA256, spoil)
				w.uploads(t)[when]()
				w.blobs.deletes = 0
				if _, err := accounts.Import(ctx, owner, "", bytes.NewReader(file), int64(len(file))); !kernel.Is(err, kernel.KindInvalid) {
					t.Fatalf("%s, %s: %v, want the damage named", how, when, err)
				}
				w.wantNoDelete(t, when)
				w.wantUpload(t, when)
			})
		}
	}
}

// A picture the server draws for a version that is then refused.
func testUploadKeptGenerated(t *testing.T, s Store) {
	for _, when := range []string{"no upload", "upload before", "upload before the write", "upload after the write"} {
		inBothStorages(t, s, "drawn, "+when, func(t *testing.T, w *keptWorld) {
			w.uploads(t)[when]()
			err := w.files.WriteGenerated(ctx, owner, w.ref, w.data, func(files.RecordFiles) error { return errNotAdopted })
			if !errors.Is(err, errNotAdopted) {
				t.Fatalf("%s: %v", when, err)
			}
			w.wantUpload(t, when)
		})
	}
}
