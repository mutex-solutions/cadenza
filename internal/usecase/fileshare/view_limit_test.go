package fileshare

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"runtime"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// withBlock is an opened file whose one filled template has this data and view.
func withBlock(t *testing.T, data, view string) *cadenzafile.File {
	t.Helper()
	raw := []byte(`{"template":"progress","data":` + data + `,"view":` + view + `}`)
	sum := sha256.Sum256(raw)
	ref := media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(raw)), Type: media.TypeOctetStream, Name: "block.json"}
	m := cadenzafile.Manifest{Sender: cadenzafile.Sender{Name: "Alex"}, Artifact: cadenzafile.Artifact{ID: "t_1", Title: "Plan", Kind: "post",
		Version: 1, Blocks: []cadenzafile.Block{{View: ref}}}}
	var b bytes.Buffer
	src := func(context.Context, string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(raw)), nil }
	if err := cadenzafile.Write(t.Context(), &b, m, cadenzafile.Content{}, ed25519.NewKeyFromSeed(make([]byte, 32)), src); err != nil {
		t.Fatal(err)
	}
	f, err := cadenzafile.Open(bytes.NewReader(b.Bytes()), int64(b.Len()), cadenzafile.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// A filled template with more parts than any page holds is refused while they
// are counted, before the view is made.
func TestAViewsPartsAreCountedBeforeItIsMade(t *testing.T) {
	list := func(n int) string { return "[" + strings.Repeat("{},", n-1) + "{}]" }
	for name, c := range map[string]struct {
		view string
		ok   bool
	}{
		"as many parts as pages can hold": {`{"template":"progress","slots":` + list(maxViewParts) + `}`, true},
		"one more":                        {`{"template":"progress","slots":` + list(maxViewParts+1) + `}`, false},
		"far more":                        {`{"template":"progress","slots":` + list(400_000) + `}`, false},
		"far too many pages":              {`{"template":"progress","slots":[],"pages":` + list(400_000) + `}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := withBlock(t, `{}`, c.view)
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, err := importedBlocks(f)
			runtime.ReadMemStats(&after)
			used := (after.TotalAlloc - before.TotalAlloc) >> 20
			if c.ok && err != nil || !c.ok && !kernel.Is(err, kernel.KindInvalid) || used > 20 {
				t.Errorf("%d MB: %v", used, err)
			}
		})
	}
}

// A list anywhere in a filled template counts, before its data or view is made.
func TestAFilledTemplatesListsAreCountedAtAnyDepth(t *testing.T) {
	holders := "[" + strings.Repeat("{},", 100_000) + "{}]"
	names := "[" + strings.Repeat(`"",`, 400_000) + `""]`
	slot := func(value string) string {
		return `{"template":"progress","slots":[{"name":"l","block":"list","label":"L","value":` + value + `}]}`
	}
	for name, c := range map[string]struct {
		data, view string
		ok         bool
	}{
		"in a part's value":         {`{}`, slot(holders), false},
		"deeper in it":              {`{}`, slot(`{"rows":[{"cells":` + holders + `}]}`), false},
		"in a page's list of parts": {`{}`, `{"template":"progress","slots":[],"pages":[{"id":"a","slots":` + names + `}]}`, false},
		"in a drawing's box":        {`{}`, slot(`{"file":{"drawing":{"box":[` + strings.Repeat("0,", 400_000) + `0]}}}`), false},
		"in the data":               {`{"l":` + holders + `}`, slot(`[]`), false},
		"text that looks like many": {`{}`, slot(`["` + strings.Repeat("{},[", 100_000) + `"]`), true},
	} {
		t.Run(name, func(t *testing.T) {
			f := withBlock(t, c.data, c.view)
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, err := importedBlocks(f)
			runtime.ReadMemStats(&after)
			if used := (after.TotalAlloc - before.TotalAlloc) >> 20; c.ok && err != nil || !c.ok && !kernel.Is(err, kernel.KindInvalid) || used > 20 {
				t.Errorf("%d MB: %v", used, err)
			}
		})
	}
}
