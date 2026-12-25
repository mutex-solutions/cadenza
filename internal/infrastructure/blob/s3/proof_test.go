package s3

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// putUpload sends bytes to a signed upload link with exactly its headers.
func putUpload(t *testing.T, up files.Upload, body []byte) int {
	t.Helper()
	req, err := http.NewRequest(up.Method, up.URL, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range up.Headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// prepareFor asks for an upload of ref as owner and returns the signed upload
// and its grant id.
func prepareFor(t *testing.T, svc *files.Service, owner kernel.OwnerID, ref media.FileRef) (files.Upload, string) {
	t.Helper()
	out, err := svc.PrepareUpload(context.Background(), owner, []media.FileRef{ref})
	if err != nil || len(out.Uploads) != 1 {
		t.Fatalf("%s upload: %+v %v", owner, out, err)
	}
	id := out.Uploads[0].Headers["X-Amz-Meta-Upload-Id"]
	if id == "" {
		t.Fatalf("%s's upload has no signed upload id header: %+v", owner, out.Uploads[0])
	}
	return out.Uploads[0], id
}

// expectRefused checks that owner can neither confirm ref nor download it.
func expectRefused(t *testing.T, svc *files.Service, owner kernel.OwnerID, ref media.FileRef) {
	t.Helper()
	if err := svc.Confirm(context.Background(), owner, []media.FileRef{ref}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("%s claimed %s without a matching upload: %v", owner, ref.SHA256[:8], err)
	}
	if _, err := svc.DownloadURL(context.Background(), owner, ref.SHA256, ""); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("%s downloaded %s without a matching upload: %v", owner, ref.SHA256[:8], err)
	}
}

// expectProof checks the stored object's upload proof.
func expectProof(t *testing.T, store *Store, sha, want string) {
	t.Helper()
	if _, proof, exists, err := store.UploadProof(context.Background(), sha); err != nil || !exists || proof != want {
		t.Fatalf("UploadProof = %q %v %v, want %q", proof, exists, err, want)
	}
}

// The S3 path proves the same as disk: a blob stored for another account is
// claimed only after bytes were PUT through that owner's own signed upload,
// whose id is kept in x-amz-meta-upload-id and read back on confirm.
func TestClaimNeedsOwnUploadProof(t *testing.T) {
	fake := newFakeS3(t)
	srv := httptest.NewServer(fake)
	defer srv.Close()
	store := newStore(t, testConfig(srv.URL))
	repo := &memRecords{recs: map[string]files.Record{}, uploads: map[string]bool{}, grants: map[string][]files.Grant{}}
	svc := files.NewService(repo, store, kernel.NewFakeClock(time.Now()))
	ctx := context.Background()

	data := []byte("the hidden report")
	ref := media.FileRef{SHA256: shaHex(data), Size: int64(len(data)), Type: media.TypePDF, Name: "r.pdf"}

	alice, aliceID := prepareFor(t, svc, "o_alice", ref)
	if code := putUpload(t, alice, data); code != http.StatusOK {
		t.Fatalf("alice PUT = %d", code)
	}
	if err := svc.Confirm(ctx, "o_alice", []media.FileRef{ref}); err != nil {
		t.Fatal(err)
	}

	// Bob asks for an upload of the same hash and size but never PUTs.
	bob, bobID := prepareFor(t, svc, "o_bob", ref)
	if bobID == aliceID {
		t.Fatalf("bob's upload id = %q, same as alice's", bobID)
	}
	expectRefused(t, svc, "o_bob", ref)

	// Wrong bytes are refused by the store and leave alice's proof in place.
	if code := putUpload(t, bob, bytes.Repeat([]byte("x"), len(data))); code != http.StatusBadRequest {
		t.Fatalf("bob PUT of wrong bytes = %d", code)
	}
	expectProof(t, store, ref.SHA256, aliceID)
	expectRefused(t, svc, "o_bob", ref)

	// Through his own grant, bob's upload records his id as the proof.
	if code := putUpload(t, bob, data); code != http.StatusOK {
		t.Fatalf("bob PUT = %d", code)
	}
	expectProof(t, store, ref.SHA256, bobID)
	if err := svc.Confirm(ctx, "o_bob", []media.FileRef{ref}); err != nil {
		t.Fatalf("bob after his own upload: %v", err)
	}
	for _, owner := range []kernel.OwnerID{"o_alice", "o_bob"} {
		if _, err := svc.DownloadURL(ctx, owner, ref.SHA256, ""); err != nil {
			t.Fatalf("%s download after both uploaded: %v", owner, err)
		}
	}
}
