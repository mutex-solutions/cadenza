// Package drawing reads Excalidraw scenes without rendering them.
package drawing

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode"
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
	if len(b) > MaxScene || !utf8.Valid(b) {
		return nil, nil, kernel.Invalid("expected an Excalidraw file up to 2 MB")
	}
	if err := decode(b, &doc); err != nil {
		return nil, nil, err
	}
	if doc["type"] != "excalidraw" {
		return nil, nil, kernel.Invalid("expected an Excalidraw file")
	}
	raw, ok := doc["elements"].([]any)
	if !ok || len(raw) > MaxShapes {
		return nil, nil, kernel.Invalid("a drawing needs a list of up to 5,000 shapes")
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

// Check verifies that the supplied pictures cover all references.
func (s Scene) Check(inside []string) error {
	doc, els := s.doc, s.elements
	files, ok := doc["files"].(object)
	if !ok && doc["files"] != nil || len(files) > MaxImages || len(inside) > MaxImages {
		return kernel.Invalid("a drawing can hold up to 20 pictures")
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

// Short describes the live shapes, with bound labels beside their shapes.
func (s Scene) Short() string {
	els := s.active()
	labels := map[string]string{}
	for _, e := range els {
		if id := str(e["containerId"]); id != "" {
			labels[id] = str(e["text"])
		}
	}
	var out strings.Builder
	for _, e := range els {
		if str(e["containerId"]) != "" {
			continue
		}
		id := str(e["id"])
		fmt.Fprintf(&out, "%s %s ", printableID(id), str(e["type"]))
		start, _ := e["startBinding"].(object)
		end, _ := e["endBinding"].(object)
		if start != nil && end != nil {
			fmt.Fprintf(&out, "%s -> %s", printableID(str(start["elementId"])), printableID(str(end["elementId"])))
		} else {
			fmt.Fprintf(&out, "%.0f,%.0f %.0f×%.0f", num(e["x"]), num(e["y"]), num(e["width"]), num(e["height"]))
		}
		if text := str(e["text"]); text != "" {
			fmt.Fprintf(&out, " %q", text)
		} else if labels[id] != "" {
			fmt.Fprintf(&out, " %q", labels[id])
		}
		out.WriteByte('\n')
	}
	return out.String()
}

func printableID(id string) string {
	if strings.IndexFunc(id, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return strconv.Quote(id)
	}
	return id
}

func checkElement(e object, i int, ids map[string]bool) error {
	switch str(e["type"]) {
	case "rectangle", "diamond", "ellipse", "text", "line", "arrow", "freedraw", "image", "frame", "magicframe":
	default:
		return kernel.Invalid("unknown shape at %d", i+1)
	}
	for _, key := range []string{"x", "y", "width", "height", "angle", "fontSize"} {
		if v, ok := e[key]; ok {
			if _, number := v.(float64); !number {
				return kernel.Invalid("expected a number for %s", key)
			}
		}
	}
	if id := str(e["id"]); id != "" {
		if ids[id] {
			return kernel.Invalid("duplicate shape id")
		}
		ids[id] = true
	}
	if link := e["link"]; link != nil && link != "" {
		if !safeLink(str(link)) {
			return kernel.Invalid("use an http, https or mailto link")
		}
	}
	return nil
}

func safeLink(link string) bool {
	u, err := url.Parse(link)
	return err == nil && (u.Scheme == "mailto" || (u.Scheme == "http" || u.Scheme == "https") && u.Host != "")
}

// Dimensions returns the unrotated bounds of the shapes for the CLI when
// the editor has not yet supplied the picture's box.
func (s Scene) Dimensions() (float64, float64) {
	var left, top, right, bottom float64
	for i, e := range s.active() {
		x, y := num(e["x"]), num(e["y"])
		if i == 0 {
			left, right, top, bottom = x, x, y, y
		}
		left, top = min(left, x), min(top, y)
		right, bottom = max(right, x+num(e["width"])), max(bottom, y+num(e["height"]))
	}
	return right - left, bottom - top
}
