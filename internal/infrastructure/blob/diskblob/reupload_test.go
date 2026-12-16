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
)

// An upload of bytes already stored is checked like a new one: other bytes
// of the same length are refused and the stored file stays as it was. The
// upload is how an account shows it has a file, so it must not pass unread.
func TestReuploadOfStoredBytesIsChecked(t *testing.T) {
	e := newEnv(t, 0)
	data := []byte("someone else's file")
	e.upload(t, data, media.TypeOctetStream)
	up, err := e.store.PresignPut(context.Background(), "u_other", ref(data, media.TypeOctetStream), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	fake := bytes.Repeat([]byte("x"), len(data))
	if resp, b := do(t, up.Method, up.URL, fake, up.Headers); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT of other bytes = %d %s, want 400", resp.StatusCode, b)
	}
	r := ref(data, media.TypeOctetStream)
	if b, err := os.ReadFile(filepath.Join(e.dir, "sha256", r.SHA256[:2], r.SHA256[2:])); err != nil || !bytes.Equal(b, data) {
		t.Fatalf("stored file = %q %v", b, err)
	}
	if _, proof, _, err := e.store.UploadProof(context.Background(), r.SHA256); err != nil || proof != "u_1" {
		t.Fatalf("a refused upload changed the proof: %q %v", proof, err)
	}
	e.upload(t, data, media.TypeOctetStream)
}
