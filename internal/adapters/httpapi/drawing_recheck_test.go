package httpapi_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit/pace"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func recheckFill(prefix, unit, suffix string, size int) string {
	return prefix + strings.Repeat(unit, (size-len(prefix)-len(suffix))/len(unit)) + suffix
}

// One save of the largest files allowed while another person writes to their
// own account, on SQLite with the real file storage of the tests. Measured,
// with fresh inputs: the costliest files that are accepted, and the crafted
// picture of the first review in both places.
func TestRecheckLargestDrawingSaveBesideAnotherWriter(t *testing.T) {
	const svgSize, sceneSize = 3 << 20, 2 << 20
	chain := strings.Repeat(`{"":`, 9000) + `0` + strings.Repeat(`}`, 9000)
	dense := `{"type":"excalidraw","elements":[{"id":"a","type":"rectangle","x":0,"y":0,"width":10,"height":10,"z":[` + strings.TrimSuffix(strings.Repeat(chain+",", 19), ",") + `]}],"pad":"`
	for _, c := range []struct{ name, svg, dark, scene, want string }{
		{"the costliest accepted files", recheckFill(`<svg `, `xmlns:a="b" `, `/>`, svgSize), recheckFill(`<svg `, `a="url(#a)" `, `/>`, svgSize),
			dense + strings.Repeat("x", sceneSize-len(dense)-2) + `"}`, "200"},
		{"the crafted picture, light and dark", recheckFill(`<svg><style>a{b:`, "url(#", `)}</style></svg>`, svgSize), recheckFill(`<svg><rect fill="`, "URL (#", `)"/></svg>`, svgSize),
			dense + strings.Repeat("y", sceneSize-len(dense)-2) + `"}`, "400"},
	} {
		w := newTogether(t)
		id, _ := w.reviewDrawing(t)
		in := spec.DrawingInput{DrawingViews: spec.DrawingViews{
			PNG:     w.reviewPut(t, w.anaToken, "map.png", media.TypePNG, "picture of "+c.name),
			SVG:     w.reviewPut(t, w.anaToken, "map.svg", media.TypeOctetStream, c.svg),
			SVGDark: w.reviewPut(t, w.anaToken, "dark.svg", media.TypeOctetStream, c.dark),
			Box:     []float64{0, 0, 20, 20}},
			File: w.reviewPut(t, w.anaToken, "map.excalidraw", media.TypeOctetStream, c.scene)}
		other := w.reviewPut(t, w.maiToken, "own.png", media.TypePNG, "mai's own picture")
		done := make(chan string, 1)
		start := time.Now()
		go func() { done <- w.reviewSave(t, id, w.anaToken, in, 1) }()
		var writes int
		var slowest time.Duration
		var got string
		for got == "" {
			at := time.Now()
			_, err := w.Library.Upload(context.Background(), w.mai, library.UploadArtifactInput{Title: "Mai's own", Files: []media.FileRef{other}})
			w.must(t, err)
			writes++
			slowest = max(slowest, time.Since(at))
			select {
			case got = <-done:
			default:
			}
		}
		took := time.Since(start)
		t.Logf("%s (%d + %d + %d bytes): the save answered %.3s in %v; the other person wrote %d times meanwhile, the slowest took %v", c.name, len(c.svg), len(c.dark), len(c.scene), got, took, writes, slowest)
		if !strings.HasPrefix(got, c.want) {
			t.Errorf("%s: %.200s, want %s", c.name, got, c.want)
		}
		if took > pace.Within(3*time.Second) || slowest > time.Second {
			t.Errorf("%s: the save took %v and another person's write waited %v; want under 3s and 1s", c.name, took, slowest)
		}
	}
}

// The files of a save are read and checked before the transaction opens.
// What changes while they are read must still decide the save:
// the right taken away, the drawing deleted. (A second save of the same
// drawing waits until the first has read its files; then one of the two
// becomes the version and the other hears that the drawing changed.)
func TestRecheckDrawingSaveWhenThingsChangeWhileItsFilesAreRead(t *testing.T) {
	for _, c := range []struct {
		name     string
		between  func(t *testing.T, w *together, id string)
		kind     kernel.Kind
		versions int
	}{
		{"the right is lowered to view", func(t *testing.T, w *together, id string) {
			w.place(t, w.ana, id, w.mai, librarydomain.RoleView, librarydomain.ShareIn)
		}, kernel.KindNotFound, 1},
		{"the person is removed", func(t *testing.T, w *together, id string) {
			w.place(t, w.ana, id, w.mai, librarydomain.RoleEdit, librarydomain.ShareRemoved)
		}, kernel.KindNotFound, 1},
		{"the drawing is deleted", func(t *testing.T, w *together, id string) {
			w.must(t, w.Library.Delete(t.Context(), w.ana, id))
		}, kernel.KindNotFound, -1},
	} {
		w := newTogether(t)
		id, _ := w.reviewDrawing(t)
		x := w.editor(t, id)
		in := w.reviewScene(t, w.maiToken, "mai while reading")
		slow := readsSlowly{Files: w.Files, hash: in.SVGDark.SHA256, reading: make(chan struct{}), release: make(chan struct{})}
		d := specmap.DrawingFromSpec(in)
		d.BaseVersion = 1
		saved := make(chan error, 1)
		go func() {
			_, err := w.overWithFiles(w.Store.Library(), slow).SaveDrawing(context.Background(), x, d)
			saved <- err
		}()
		<-slow.reading
		changed := make(chan struct{})
		go func() { defer close(changed); c.between(t, w, id) }()
		select {
		case <-changed:
			close(slow.release)
		case <-time.After(5 * time.Second):
			t.Errorf("%s: this waits for as long as the other save reads its files", c.name)
			close(slow.release)
			<-changed
		}
		err := <-saved
		t.Logf("%s while the files are read: the save answers %v", c.name, err)
		if !kernel.Is(err, c.kind) {
			t.Errorf("%s: the save answered %v, want %s", c.name, err, c.kind)
		}
		if c.versions > 0 {
			if n := w.reviewVersions(t, id); n != c.versions {
				t.Errorf("%s: %d versions, want %d", c.name, n, c.versions)
			}
		}
		for _, f := range []media.FileRef{in.File, in.PNG, in.SVG, in.SVGDark} {
			if _, err := w.Store.Files().GetFile(t.Context(), w.ana, f.SHA256); !kernel.Is(err, kernel.KindNotFound) {
				t.Errorf("%s: the owner now has %s of the refused save: %v", c.name, f.Name, err)
			}
		}
	}
}
