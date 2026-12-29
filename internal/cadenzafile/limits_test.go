package cadenzafile

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"runtime"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// allocated is how many bytes fn allocates.
func allocated(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// A file with far more entries than the limit is refused while its directory
// is read, not after all of it is in memory.
func TestOpenStopsReadingADirectoryThatIsTooLong(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for i := range 200_000 {
		if _, err := z.CreateHeader(&zip.FileHeader{Name: fmt.Sprint(i), Method: zip.Store}); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	var err error
	used := allocated(func() { _, err = Bytes(b.Bytes(), DefaultLimits) })
	if !kernel.Is(err, kernel.KindInvalid) || used > 10<<20 {
		t.Fatalf("refusing 200,000 entries took %d bytes: %v", used, err)
	}
}

// The largest file the format allows still opens.
func TestOpenReadsAsManyEntriesAsTheLimit(t *testing.T) {
	files := map[string][]byte{}
	a := Artifact{ID: "t_1", Title: "Plan", Kind: "post", Version: 1}
	for i := range DefaultLimits.MaxEntries - 4 {
		r := ref("a.html", []byte(fmt.Sprint(i)))
		files[r.SHA256] = []byte(fmt.Sprint(i))
		a.BlockFiles = append(a.BlockFiles, r)
	}
	var b bytes.Buffer
	src := func(_ context.Context, sha string) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(files[sha])), nil
	}
	if err := Write(ctx, &b, Manifest{Artifact: a, Sender: Sender{Name: "Alex"}}, Content{}, key(), src); err != nil {
		t.Fatal(err)
	}
	if _, err := Bytes(b.Bytes(), DefaultLimits); err != nil {
		t.Fatal(err)
	}
}

// A manifest can't list one file over and over: each listing is work.
func TestOpenRefusesMoreListedFilesThanEntries(t *testing.T) {
	data := []byte("<p>hello</p>")
	r := ref("page.html", data)
	many := make([]media.FileRef, DefaultLimits.MaxEntries+1)
	for i := range many {
		many[i] = r
	}
	var b bytes.Buffer
	src := func(context.Context, string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }
	m := Manifest{Artifact: Artifact{ID: "t_1", Title: "Plan", Kind: "post", Version: 1, BlockFiles: many}, Sender: Sender{Name: "Alex"}}
	if err := Write(ctx, &b, m, Content{}, key(), src); err != nil {
		t.Fatal(err)
	}
	if _, err := Bytes(b.Bytes(), DefaultLimits); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("%d listings of one file: %v", len(many), err)
	}
}
