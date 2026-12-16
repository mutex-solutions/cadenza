package diskblob

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// checkUploadProof asserts the stored object's size and upload proof.
func checkUploadProof(t *testing.T, e *env, sha string, size int64, want string) {
	t.Helper()
	gotSize, proof, exists, err := e.store.UploadProof(context.Background(), sha)
	if err != nil || !exists || gotSize != size || proof != want {
		t.Fatalf("UploadProof = %d %q %v %v, want %d %q", gotSize, proof, exists, err, size, want)
	}
}

// A granted PUT records its upload id as the blob's proof; refused PUTs,
// tampered links and server-written bytes never set or keep another proof.
func TestUploadProof(t *testing.T) {
	e := newEnv(t, 0)
	ctx := context.Background()
	data := []byte("proof bytes")
	r := ref(data, media.TypePDF)

	put := func(uploadID string, body []byte) int {
		up, err := e.store.PresignPut(ctx, uploadID, r, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		resp, _ := do(t, up.Method, up.URL, body, up.Headers)
		return resp.StatusCode
	}
	if code := put("u_alice", data); code != http.StatusOK {
		t.Fatalf("first PUT = %d", code)
	}
	checkUploadProof(t, e, r.SHA256, r.Size, "u_alice")

	// A PUT of other bytes fails and leaves the proof alone.
	if code := put("u_bob", bytes.Repeat([]byte("x"), len(data))); code != http.StatusBadRequest {
		t.Fatalf("wrong bytes PUT = %d", code)
	}
	checkUploadProof(t, e, r.SHA256, r.Size, "u_alice")

	// A second owner's real upload replaces the proof with its own grant.
	if code := put("u_bob", data); code != http.StatusOK {
		t.Fatalf("second PUT = %d", code)
	}
	checkUploadProof(t, e, r.SHA256, r.Size, "u_bob")

	// Server-written bytes carry no upload proof, even over an existing blob.
	if err := e.store.WriteBlob(ctx, r.SHA256, r.Size, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	checkUploadProof(t, e, r.SHA256, r.Size, "")

	if code := put("u_carol", data); code != http.StatusOK {
		t.Fatalf("third PUT = %d", code)
	}
	if err := e.store.Delete(ctx, r.SHA256); err != nil {
		t.Fatal(err)
	}
	if _, proof, exists, err := e.store.UploadProof(ctx, r.SHA256); err != nil || exists || proof != "" {
		t.Fatalf("after Delete = %q %v %v", proof, exists, err)
	}
}
