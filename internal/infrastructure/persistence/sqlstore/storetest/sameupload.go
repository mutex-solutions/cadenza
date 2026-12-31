package storetest

// Several people upload the same file at the same moment: each one's upload
// counts for them, and for nobody else. Through the real disk store.

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

func sameUploadTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"SameUploadAtOnce":     testSameUploadAtOnce,
		"SameUploadUnsent":     testSameUploadUnsent,
		"SameUploadNobodyElse": testSameUploadNobodyElse,
		"SameUploadAgain":      testSameUploadAgain,
	}
}

// onDisk runs test on a world over disk storage, with the files service right on
// the store, as in the server: what it can do beyond files.BlobStore counts here.
func onDisk(t *testing.T, s Store, data string, test func(*testing.T, *keptWorld)) {
	t.Helper()
	w := &keptWorld{fileWorld: newFileWorld(s), data: []byte(data)}
	w.ref = w.refOf("plan.bin", w.data)
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	b, err := diskblob.New(diskblob.Config{Dir: t.TempDir(), BaseURL: srv.URL, Secret: bytes.Repeat([]byte("k"), diskblob.MinSecretBytes), Clock: w.clock})
	must(t, err)
	mux.Handle(diskblob.PathPrefix, b.Handler())
	w.blobs = &aroundWrite{writableBlobs: b, sha: w.ref.SHA256, before: func() {}, after: func() {}}
	w.files = files.NewService(s.Files(), b, w.clock)
	test(t, w)
}

const (
	secondUploader = kernel.OwnerID("o_uploader2")
	thirdUploader  = kernel.OwnerID("o_uploader3")
)

// link signs an upload of the world's file for who.
func (w *keptWorld) link(t *testing.T, who kernel.OwnerID) files.Upload {
	t.Helper()
	haveAccount(w.s, who)
	out, err := w.files.PrepareUpload(ctx, who, []media.FileRef{w.ref})
	must(t, err)
	if len(out.Uploads) != 1 {
		t.Fatalf("%s got %d uploads, want 1", who, len(out.Uploads))
	}
	return out.Uploads[0]
}

// sendThrough puts data through a signed upload and returns the storage's answer.
func sendThrough(t *testing.T, up files.Upload, data []byte) int {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, up.Method, up.URL, bytes.NewReader(data))
	must(t, err)
	for k, v := range up.Headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	must(t, err)
	must(t, res.Body.Close())
	return res.StatusCode
}

func (w *keptWorld) sent(t *testing.T, up files.Upload) {
	t.Helper()
	if code := sendThrough(t, up, w.data); code != http.StatusOK {
		t.Fatalf("the upload was answered with %d", code)
	}
}

// wantTheirs fails unless who can use the file now, and once more after a lost
// answer, and it has the right bytes.
func (w *keptWorld) wantTheirs(t *testing.T, who kernel.OwnerID) {
	t.Helper()
	for _, try := range []string{"first", "second"} {
		if err := w.files.Confirm(ctx, who, []media.FileRef{w.ref}); err != nil {
			t.Errorf("%s can't use the file they uploaded, %s try: %v", who, try, err)
			return
		}
	}
	if same, err := files.StoredBytes(ctx, w.blobs.ReadBlob, w.ref.SHA256, w.ref.Size); err != nil || !same {
		t.Errorf("%s: the stored bytes are not the file's: %v", who, err)
	}
}

func (w *keptWorld) wantNotTheirs(t *testing.T, who kernel.OwnerID, why string) {
	t.Helper()
	if err := w.files.Confirm(ctx, who, []media.FileRef{w.ref}); !kernel.HasReason(err, kernel.ReasonNotUploaded) {
		t.Errorf("%s has the file, %s: %v", who, why, err)
	}
}

func testSameUploadAtOnce(t *testing.T, s Store) {
	onDisk(t, s, "the same plan", func(t *testing.T, w *keptWorld) {
		people := []kernel.OwnerID{uploader, secondUploader, thirdUploader}
		var links []files.Upload
		for _, who := range people {
			links = append(links, w.link(t, who))
		}
		for _, up := range links {
			w.sent(t, up)
		}
		for _, who := range people {
			w.wantTheirs(t, who)
		}
	})
}

// The first person's upload never comes, or only after the second is done.
func testSameUploadUnsent(t *testing.T, s Store) {
	onDisk(t, s, "a plan that comes late", func(t *testing.T, w *keptWorld) {
		late, second := w.link(t, uploader), w.link(t, secondUploader)
		w.sent(t, second)
		w.wantTheirs(t, secondUploader)
		w.wantNotTheirs(t, uploader, "whose upload has not come")
		w.sent(t, late)
		w.wantTheirs(t, uploader)
	})
}

func testSameUploadNobodyElse(t *testing.T, s Store) {
	onDisk(t, s, "a plan of two people", func(t *testing.T, w *keptWorld) {
		first, second, third := w.link(t, uploader), w.link(t, secondUploader), w.link(t, thirdUploader)
		w.sent(t, first)
		w.sent(t, second)
		w.wantNotTheirs(t, thirdUploader, "having sent nothing")
		if code := sendThrough(t, third, bytes.ToUpper(w.data)); code != http.StatusBadRequest {
			t.Errorf("other bytes were answered with %d, want %d", code, http.StatusBadRequest)
		}
		w.wantNotTheirs(t, thirdUploader, "having sent other bytes")
		haveAccount(s, "o_nolink")
		w.wantNotTheirs(t, "o_nolink", "without having asked for an upload")
		w.wantTheirs(t, uploader)
		w.wantNotTheirs(t, thirdUploader, "once somebody else uses it")
		w.wantTheirs(t, secondUploader)
	})
}

// The answer to the first person's upload was lost, so their app sends the file
// again, before or after somebody else did.
func testSameUploadAgain(t *testing.T, s Store) {
	onDisk(t, s, "a plan sent again", func(t *testing.T, w *keptWorld) {
		w.sent(t, w.link(t, uploader))
		again, second := w.link(t, uploader), w.link(t, secondUploader)
		w.sent(t, again)
		w.sent(t, second)
		w.wantTheirs(t, uploader)
		w.wantTheirs(t, secondUploader)
	})
}
