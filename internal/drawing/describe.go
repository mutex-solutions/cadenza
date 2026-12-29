package drawing

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// An agent reads the description whole, so it ends after maxShort bytes of
// shapes, and one shape's text after maxShortText characters.
const (
	maxShort     = 20_000
	maxShortText = 200
)

// IsScene reports whether a file of a drawing is its scene, and not one of
// its pictures.
func IsScene(f media.FileRef) bool {
	return f.Size <= MaxScene && SceneName(f.Name) && media.KindOf(f.Type) != media.KindImage
}

// SceneName reports whether name is that of a scene.
func SceneName(name string) bool { return strings.HasSuffix(strings.ToLower(name), ".excalidraw") }

// Describe is version v of a drawing as an agent reads it: its size, then a
// line for each shape. p has the picture's bounds, if there is a picture.
func (s Scene) Describe(v int, p *media.DrawingPictures) string {
	n := s.Count()
	kind := "shapes"
	if n == 1 {
		kind = "shape"
	}
	var w, h float64
	if p != nil && len(p.Box) == 4 {
		w, h = p.Box[2], p.Box[3]
	} else {
		w, h = s.dimensions()
	}
	return fmt.Sprintf("drawing · version %d · %d %s · %.0f×%.0f\n%s", v, n, kind, w, h, s.Short())
}

// Short describes the live shapes, with bound labels beside their shapes.
// The last line counts those that are left out.
func (s Scene) Short() string {
	els := s.active()
	labels := map[string]string{}
	for _, e := range els {
		if id := str(e["containerId"]); id != "" {
			labels[id] = str(e["text"])
		}
	}
	var out strings.Builder
	left := 0
	for _, e := range els {
		if str(e["containerId"]) != "" {
			continue
		}
		if left == 0 {
			if line := shortLine(e, labels); out.Len()+len(line) <= maxShort {
				out.WriteString(line)
				continue
			}
		}
		left++
	}
	if left > 0 {
		fmt.Fprintf(&out, "… %d more shapes, not listed\n", left)
	}
	return out.String()
}

func shortLine(e object, labels map[string]string) string {
	var out strings.Builder
	id := str(e["id"])
	fmt.Fprintf(&out, "%s %s ", printableID(id), str(e["type"]))
	start, _ := e["startBinding"].(object)
	end, _ := e["endBinding"].(object)
	if start != nil && end != nil {
		fmt.Fprintf(&out, "%s -> %s", printableID(str(start["elementId"])), printableID(str(end["elementId"])))
	} else {
		fmt.Fprintf(&out, "%.0f,%.0f %.0f×%.0f", num(e["x"]), num(e["y"]), num(e["width"]), num(e["height"]))
	}
	text := str(e["text"])
	if text == "" {
		text = labels[id]
	}
	if text != "" {
		fmt.Fprintf(&out, " %q", firstOf(text, maxShortText))
	}
	out.WriteByte('\n')
	return out.String()
}

// firstOf is text, or its first n characters and an ellipsis.
func firstOf(text string, n int) string {
	if first := kernel.ClipChars(text, n); first != text {
		return first + "…"
	}
	return text
}

func printableID(id string) string {
	if strings.IndexFunc(id, func(r rune) bool { return !unicode.IsPrint(r) || r == ' ' || r == '"' }) >= 0 {
		return strconv.Quote(id)
	}
	return id
}

// dimensions returns the unrotated bounds of the shapes for when the editor
// has not yet supplied the picture's box.
func (s Scene) dimensions() (float64, float64) {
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
