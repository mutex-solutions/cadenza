package e2e

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"io"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// testdata/sample.mp4 is a real, playable one-second H.264 clip (160x90,
// Constrained Baseline, 10 frames, moov before mdat; 2 KB), so templates with
// a video slot can be posted and opened without an encoder on the machine.
// It was made once with PyAV's libx264: preset veryslow, crf 30, yuv420p,
// movflags +faststart, an orange square moving across a dark frame.
//
//go:embed testdata/sample.mp4
var clip []byte

// exampleFiles are the files each template's example names.
var exampleFiles = map[string][]string{
	"feature-demo": {"demo/export.mp4", "demo/share-menu.png", "demo/done.png"},
	"ui-change":    {"shots/checkout.mp4", "shots/checkout-before.png", "shots/checkout-after.png"},
}

// The built-in templates with a video slot post their own examples, with the
// sample clip and generated screenshots standing in for the files they name;
// the clip arrives unchanged and opens by its signed link as video/mp4.
func TestVideoTemplatesPostTheirExamples(t *testing.T) {
	sum := sha256.Sum256(clip)
	clipSHA := hex.EncodeToString(sum[:])

	s := start(t)
	s.mustCadenza("login", s.url)
	s.mustCadenza("setup")
	for name, files := range exampleFiles {
		d, ok := template.Builtin(name)
		if !ok {
			t.Fatalf("%s missing", name)
		}
		for _, f := range files {
			if !bytes.Contains(d.Example, []byte(`"./`+f+`"`)) {
				t.Fatalf("%s: the example no longer names %s", name, f)
			}
			if filepath.Ext(f) == ".mp4" {
				s.file(f, clip)
			} else {
				s.file(f, screenshot(t, 320, 200))
			}
		}
		out := s.mustCadenza("post", "--new", "--title", name+" example", "--template", name, "--data", string(d.Example))
		var view spec.ThreadView
		s.api("GET", "/api/v1/threads/"+out["thread"].(string), nil, &view)
		var u spec.FileURL
		if !bytes.Contains(view.Posts[0].Attachments[0].Data, []byte(clipSHA)) {
			t.Fatalf("%s: the clip was not sent as is: %s", name, view.Posts[0].Attachments[0].Data)
		}
		s.api("GET", "/api/v1/files/"+clipSHA, nil, &u)
		res, err := http.Get(u.URL)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != "video/mp4" || !bytes.Equal(got, clip) {
			t.Fatalf("%s: GET clip: %d %q, %d bytes", name, res.StatusCode, res.Header.Get("Content-Type"), len(got))
		}
	}
}
