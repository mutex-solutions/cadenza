package diskblob

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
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

// Every upload of one file is known for as long as it may be confirmed; a file
// uploaded once has a proof that servers from before can read too.
func TestEachUploadKeepsItsProof(t *testing.T) {
	e := newEnv(t, 0)
	data := []byte("two people have this")
	r := ref(data, media.TypePDF)
	put := func(id string) {
		t.Helper()
		up, err := e.store.PresignPut(context.Background(), id, r, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if resp, b := do(t, up.Method, up.URL, data, up.Headers); resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT = %d %s", resp.StatusCode, b)
		}
	}
	has := func(id string, want bool) {
		t.Helper()
		if got, err := e.store.HasUpload(context.Background(), r.SHA256, id); err != nil || got != want {
			t.Errorf("HasUpload(%q) = %v %v, want %v", id, got, err, want)
		}
	}
	proof := e.store.proofPath(r.SHA256)
	// The clock of the test, for the time on the file.
	at := func() {
		t.Helper()
		if err := os.Chtimes(proof, e.clock.Now(), e.clock.Now()); err != nil {
			t.Fatal(err)
		}
	}
	has("u_alice", false)
	put("u_alice")
	at()
	if b, err := os.ReadFile(proof); err != nil || string(b) != "u_alice" {
		t.Fatalf("the proof of one upload = %q %v", b, err)
	}
	e.clock.Advance(time.Hour)
	put("u_bob")
	at()
	put("u_bob") // the answer was lost
	at()
	has("u_alice", true)
	has("u_bob", true)
	// A server from before reads the whole file as one id: the latest one's.
	if b, err := os.ReadFile(proof); err != nil || string(b) != "u_bob" {
		t.Errorf("the proof after two uploads = %q %v", b, err)
	}
	has("u_ali", false)
	has("", false)
	checkUploadProof(t, e, r.SHA256, r.Size, "u_bob")

	e.clock.Advance(files.UploadGrantTTL - time.Minute)
	put("u_carol")
	at()
	has("u_alice", false) // too old to be confirmed
	has("u_bob", true)
	has("u_carol", true)
	if err := e.store.Delete(context.Background(), r.SHA256); err != nil {
		t.Fatal(err)
	}
	has("u_carol", false)
	has("u_bob", false)
	if left, err := os.ReadDir(filepath.Dir(proof)); err != nil || len(left) != 0 {
		t.Errorf("left beside a deleted file: %v %v", left, err)
	}
}
