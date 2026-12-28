package fileshare_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"io"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// A file with more filled templates than an artifact holds is refused at the
// first look, before any of them is read, also when all are the same one.
func TestOpenRefusesTooManyFilledTemplatesAtFirstLook(t *testing.T) {
	raw := []byte(`{"template":"progress","data":{"summary":"x"},"view":{"template":"progress","slots":[]}}`)
	view := oldRef("block.json", media.TypeOctetStream, raw)
	for n, ok := range map[int]bool{20: true, 21: false} {
		a := cadenzafile.Artifact{ID: "t_1", Title: "Plan", Kind: "post", Version: 1}
		for i := range n {
			a.Blocks = append(a.Blocks, cadenzafile.Block{Index: i, View: view})
		}
		var file bytes.Buffer
		err := cadenzafile.Write(ctx, &file, cadenzafile.Manifest{Sender: cadenzafile.Sender{Name: "Alex"}, Artifact: a}, cadenzafile.Content{},
			ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32)), func(context.Context, string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(raw)), nil })
		if err != nil {
			t.Fatal(err)
		}
		for _, accept := range []bool{false, true} {
			_, err := newSide(t, 2).open(t, file.Bytes(), accept)
			if ok && err != nil || !ok && !kernel.Is(err, kernel.KindInvalid) {
				t.Errorf("%d filled templates, accepted %v: %v", n, accept, err)
			}
		}
	}
}
