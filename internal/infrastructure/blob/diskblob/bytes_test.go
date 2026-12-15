package diskblob

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Bytes written directly are kept only when they match their hash, and
// read back as written.
func TestReadWriteBlob(t *testing.T) {
	e := newEnv(t, 1<<20)
	ctx := context.Background()
	data := []byte("a packed file")
	sha := shaHex(data)
	if err := e.store.WriteBlob(ctx, sha, int64(len(data)), bytes.NewReader([]byte("other bytes!!"))); err == nil {
		t.Fatal("stored bytes with another hash")
	}
	if _, err := e.store.ReadBlob(ctx, sha); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("nothing stored yet: %v", err)
	}
	if err := e.store.WriteBlob(ctx, sha, int64(len(data)), bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	rc, err := e.store.ReadBlob(ctx, sha)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	if got, _ := io.ReadAll(rc); !bytes.Equal(got, data) {
		t.Fatalf("read %q", got)
	}
	if _, err := e.store.ReadBlob(ctx, "nope"); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("bad hash: %v", err)
	}
}
