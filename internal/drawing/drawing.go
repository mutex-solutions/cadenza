// Package drawing reads Excalidraw scenes without rendering them.
package drawing

import (
	"net/url"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Limits on scene bytes, picture bytes and placed pictures.
const (
	MaxScene  = 2 << 20
	MaxSVG    = 3 << 20
	MaxImages = 20
	MaxShapes = 5000
)

type object = map[string]any

func str(x any) string  { s, _ := x.(string); return s }
func num(x any) float64 { n, _ := x.(float64); return n }

// Scene is a decoded drawing. Read it once for checking, editing and display.
type Scene struct {
	doc      object
	elements []object
}

// Read checks the scene structure. Check verifies its picture references.
func Read(b []byte) (Scene, error) {
	doc, els, err := parse(b)
	return Scene{doc, els}, err
}

func parse(b []byte) (object, []object, error) {
	var doc object
	if len(b) > MaxScene {
		return nil, nil, tooLarge("this drawing", len(b), MaxScene)
	}
	if !utf8.Valid(b) {
		return nil, nil, kernel.Invalid("expected an Excalidraw file")
	}
	if err := decode(b, &doc); err != nil {
		return nil, nil, err
	}
	if doc["type"] != "excalidraw" {
		return nil, nil, kernel.Invalid("expected an Excalidraw file")
	}
	raw, ok := doc["elements"].([]any)
	if !ok {
		return nil, nil, kernel.Invalid("a drawing needs a list of shapes")
	}
	if len(raw) > MaxShapes {
		return nil, nil, tooManyShapes(len(raw))
	}
	shapes := make([]object, len(raw))
	ids := map[string]bool{}
	for i, v := range raw {
		e, _ := v.(object)
		if err := checkElement(e, i, ids); err != nil {
			return nil, nil, err
		}
		shapes[i] = e
	}
	return doc, shapes, nil
}

// Check validates a scene against the hashes of its uploaded pictures.
func Check(b []byte, inside []string) error {
	s, err := Read(b)
	if err != nil {
		return err
	}
	return s.Check(inside)
}

// Check is for a scene about to be stored: every shape can be opened, and the
// supplied pictures cover all references. Read is enough for a stored one,
// which may be from before these checks.
func (s Scene) Check(inside []string) error {
	if err := s.CheckShapes(); err != nil {
		return err
	}
	return s.CheckPictures(inside)
}

// CheckPictures is Check without the shapes, for a scene stored before.
func (s Scene) CheckPictures(inside []string) error {
	doc, els := s.doc, s.elements
	files, ok := doc["files"].(object)
	if !ok && doc["files"] != nil {
		return kernel.Invalid("expected the drawing's pictures by id")
	}
	if n := max(len(files), len(inside)); n > MaxImages {
		return TooManyPictures(n)
	}
	known := map[string]bool{}
	for _, h := range inside {
		if media.ValidSHA256(h) {
			known["file:"+h] = true
		}
	}
	for _, v := range files {
		f, _ := v.(object)
		if !known[str(f["dataURL"])] {
			return kernel.Invalid("a drawing picture is missing")
		}
	}
	for _, e := range els {
		if e["type"] == "image" && e["isDeleted"] != true && files[str(e["fileId"])] == nil {
			return kernel.Invalid("a shape needs its picture")
		}
	}
	return nil
}

func (s Scene) active() []object {
	els := s.elements
	out := make([]object, 0, len(els))
	for _, e := range els {
		if e["isDeleted"] != true {
			out = append(out, e)
		}
	}
	return out
}

// Count counts live elements in the scene.
func (s Scene) Count() int {
	n := 0
	for _, e := range s.elements {
		if e["isDeleted"] != true {
			n++
		}
	}
	return n
}

// Words extracts text in reading order for search and accessible descriptions.
func (s Scene) Words() string {
	els := s.active()
	sort.SliceStable(els, func(i, j int) bool {
		x, y := els[i], els[j]
		if num(x["y"]) == num(y["y"]) {
			return num(x["x"]) < num(y["x"])
		}
		return num(x["y"]) < num(y["y"])
	})
	var words []string
	for _, e := range els {
		if s := str(e["text"]); s != "" {
			words = append(words, s)
		}
	}
	r := []rune(strings.Join(words, "\n"))
	return string(r[:min(len(r), 20000)])
}

func checkElement(e object, i int, ids map[string]bool) error {
	if !slices.Contains(shapeTypes, str(e["type"])) {
		return unknownType(e, i)
	}
	for _, key := range []string{"x", "y", "width", "height", "angle", "fontSize"} {
		if v, ok := e[key]; ok {
			if _, number := v.(float64); !number {
				return kernel.Invalid("shape %s: %q must be a number", shapeName(e, i), key).WithFix("write it without quotes, such as \"%s\": 40", key)
			}
		}
	}
	if id := str(e["id"]); id != "" {
		if ids[id] {
			return kernel.Invalid("two shapes have the id %s", quoted(id)).WithFix("give each shape its own id")
		}
		ids[id] = true
	}
	if link := e["link"]; link != nil && link != "" {
		if !safeLink(str(link)) {
			return kernel.Invalid("shape %s has a link that is not allowed", shapeName(e, i)).WithFix("use an http, https or mailto link")
		}
	}
	return nil
}

func safeLink(link string) bool {
	u, err := url.Parse(link)
	return err == nil && (u.Scheme == "mailto" || (u.Scheme == "http" || u.Scheme == "https") && u.Host != "")
}
