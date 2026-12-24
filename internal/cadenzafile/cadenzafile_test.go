package cadenzafile

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

var ctx = context.Background()

func key() ed25519.PrivateKey { return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, 32)) }

func ref(name string, data []byte) media.FileRef {
	sum := sha256.Sum256(data)
	return media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Type: media.TypeHTML, Name: name}
}

// sample writes a signed file holding one page.
func sample(t testing.TB) ([]byte, media.FileRef) {
	t.Helper()
	data := []byte("<p>hello</p>")
	r := ref("page.html", data)
	m := Manifest{Artifact: Artifact{ID: "t_1", Title: "Launch plan", Kind: "upload", Version: 3, Files: []media.FileRef{r}},
		Sender: Sender{Name: "Alex Le"}, CreatedAt: 1}
	var b bytes.Buffer
	src := func(_ context.Context, sha string) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(data)), nil
	}
	if err := Write(ctx, &b, m, Content{Body: "# Plan\n<script>x</script>"}, key(), src); err != nil {
		t.Fatal(err)
	}
	return b.Bytes(), r
}

func TestRoundTrip(t *testing.T) {
	b, r := sample(t)
	f, err := Bytes(b, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	m := f.Manifest
	if m.Artifact.Title != "Launch plan" || m.Artifact.Version != 3 || m.Sender.Name != "Alex Le" || f.Body != "# Plan\n<script>x</script>" {
		t.Fatalf("%+v %q", m, f.Body)
	}
	if m.Sender.Key != PublicKey(key().Public().(ed25519.PublicKey)) || len(m.Sender.Fingerprint()) != 14 {
		t.Fatalf("sender: %+v %s", m.Sender, m.Sender.Fingerprint())
	}
	rc, err := f.OpenFile(r.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(rc)
	if err != nil || string(got) != "<p>hello</p>" || f.Size(r.SHA256) != r.Size || len(f.Hashes()) != 1 {
		t.Fatalf("%q %v", got, err)
	}
}

// The readable page shows the text as text: nothing in it runs.
func TestPageEscapes(t *testing.T) {
	b, _ := sample(t)
	z, _ := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	for _, e := range z.File {
		if e.Name != namePage {
			continue
		}
		rc, _ := e.Open()
		page, _ := io.ReadAll(rc)
		if strings.Contains(string(page), "<script>") || !strings.Contains(string(page), "Launch plan") ||
			!strings.Contains(string(page), "files/") {
			t.Fatalf("page: %s", page)
		}
		return
	}
	t.Fatal("no readable page")
}

// rezip rewrites a file's entries through change, which may drop, edit or
// add entries.
func rezip(t *testing.T, b []byte, change func(name string, data []byte) (string, []byte)) []byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, e := range z.File {
		rc, _ := e.Open()
		data, _ := io.ReadAll(rc)
		name, data := change(e.Name, data)
		if name == "" {
			continue
		}
		fw, _ := w.Create(name)
		_, _ = fw.Write(data)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestRefusesTampering(t *testing.T) {
	b, r := sample(t)
	cases := map[string]func(string, []byte) (string, []byte){
		"title changed": func(n string, d []byte) (string, []byte) {
			if n == nameManifest {
				d = bytes.Replace(d, []byte("Launch plan"), []byte("Lunch plan!"), 1)
			}
			return n, d
		},
		"text changed": func(n string, d []byte) (string, []byte) {
			if n == nameContent {
				d = []byte("other")
			}
			return n, d
		},
		"no signature": func(n string, d []byte) (string, []byte) {
			if n == nameSignature {
				return "", nil
			}
			return n, d
		},
		"file missing": func(n string, d []byte) (string, []byte) {
			if strings.HasPrefix(n, filesDir) {
				return "", nil
			}
			return n, d
		},
		"path outside": func(n string, d []byte) (string, []byte) {
			if n == namePage {
				return "../../etc/passwd", d
			}
			return n, d
		},
		"nested path": func(n string, d []byte) (string, []byte) {
			if n == namePage {
				return filesDir + "../" + r.SHA256, d
			}
			return n, d
		},
	}
	for name, change := range cases {
		if _, err := Bytes(rezip(t, b, change), DefaultLimits); err == nil || !strings.Contains(err.Error(), "not a valid Cadenza file") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// File bytes swapped for others of the same size fail as they are read.
func TestFileBytesChecked(t *testing.T) {
	b, r := sample(t)
	bad := rezip(t, b, func(n string, d []byte) (string, []byte) {
		if strings.HasPrefix(n, filesDir) {
			d = []byte("<p>HELLO</p>")
		}
		return n, d
	})
	f, err := Bytes(bad, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	rc, _ := f.OpenFile(r.SHA256)
	if _, err := io.ReadAll(rc); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("swapped bytes: %v", err)
	}
}

func TestFileReadErrorRefusesDamagedAttachment(t *testing.T) {
	r := checked{r: iotest.ErrReader(zip.ErrChecksum), want: "attachment", h: sha256.New()}
	_, err := io.ReadAll(&r)
	var invalid *kernel.Error
	if !errors.Is(err, zip.ErrChecksum) || !errors.As(err, &invalid) || invalid.Kind != kernel.KindInvalid || invalid.Fix == "" {
		t.Fatalf("want a damaged Cadenza file error with a fix, got %v", err)
	}
}

func TestLimits(t *testing.T) {
	b, _ := sample(t)
	for name, lim := range map[string]Limits{
		"file size": {MaxFileBytes: 10, MaxEntries: 10, MaxUnpacked: 1 << 20, MaxManifest: 1 << 20},
		"entries":   {MaxFileBytes: 1 << 20, MaxEntries: 2, MaxUnpacked: 1 << 20, MaxManifest: 1 << 20},
		"unpacked":  {MaxFileBytes: 1 << 20, MaxEntries: 10, MaxUnpacked: 100, MaxManifest: 1 << 20},
		"manifest":  {MaxFileBytes: 1 << 20, MaxEntries: 10, MaxUnpacked: 1 << 20, MaxManifest: 10},
	} {
		if _, err := Bytes(b, lim); err == nil {
			t.Errorf("%s: accepted past the limit", name)
		}
	}
	if _, err := Bytes([]byte("not a zip"), DefaultLimits); err == nil {
		t.Error("accepted a non-ZIP")
	}
}

func TestNewerFormatAsksForUpdate(t *testing.T) {
	data := []byte("x")
	m := Manifest{Format: 0, Artifact: Artifact{Title: "x", Files: []media.FileRef{ref("a.html", data)}}}
	var b bytes.Buffer
	src := func(context.Context, string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }
	if err := Write(ctx, &b, m, Content{}, key(), src); err != nil {
		t.Fatal(err)
	}
	// Re-sign a manifest claiming a newer format.
	newer := rezip(t, b.Bytes(), func(n string, d []byte) (string, []byte) {
		if n == nameManifest {
			d = bytes.Replace(d, []byte(`"format": 2`), []byte(`"format": 9`), 1)
		}
		return n, d
	})
	if _, err := Bytes(newer, DefaultLimits); err == nil || !strings.Contains(err.Error(), "format 9") {
		t.Fatalf("newer format: %v", err)
	}
}

// A filled template travels as its view, with the files it points to; the
// opened artifact keeps those files and not the view's JSON, and the
// readable page says the template's words.
func TestBlocksRoundTrip(t *testing.T) {
	view, shot := []byte(`{"view":{"template":"note","slots":[]}}`), []byte("webp-bytes")
	v, s := ref("block-1-note.json", view), ref("shot.webp", shot)
	m := Manifest{Artifact: Artifact{Title: "Note", Blocks: []Block{{Index: 0, View: v}}, BlockFiles: []media.FileRef{s}},
		Sender: Sender{Name: "Alex"}, CreatedAt: 1}
	stored := map[string][]byte{v.SHA256: view, s.SHA256: shot}
	src := func(_ context.Context, sha string) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(stored[sha])), nil
	}
	var b bytes.Buffer
	if err := Write(ctx, &b, m, Content{Text: "Summary\nIt <b>works</b>."}, key(), src); err != nil {
		t.Fatal(err)
	}
	f, err := Bytes(b.Bytes(), DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Hashes(); len(got) != 1 || got[0] != s.SHA256 || len(f.Files()) != 1 {
		t.Fatalf("kept files: %v", got)
	}
	got, err := f.View(f.Manifest.Artifact.Blocks[0])
	if err != nil || !bytes.Equal(got, view) {
		t.Fatalf("view: %q %v", got, err)
	}
	page, _ := Page(f.Manifest, Content{Text: "Summary\nIt <b>works</b>."})
	if !strings.Contains(string(page), "It &lt;b&gt;works&lt;/b&gt;.") || !strings.Contains(string(page), `href="files/`+s.SHA256+`"`) {
		t.Fatalf("page: %s", page)
	}
	// A manifest naming a view the file does not hold is refused.
	missing := rezip(t, b.Bytes(), func(n string, d []byte) (string, []byte) {
		if n == filesDir+v.SHA256 {
			return "", nil
		}
		return n, d
	})
	if _, err := Bytes(missing, DefaultLimits); err == nil {
		t.Error("opened a file without its filled template")
	}
}
