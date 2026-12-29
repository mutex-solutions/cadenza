package drawing

import (
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// What a refused change says: which shape, and what to write instead.

// shapeTypes are the types a shape can have.
var shapeTypes = []string{"rectangle", "diamond", "ellipse", "text", "line", "arrow", "freedraw", "image", "frame", "magicframe"}

// addable are the types an agent is told to add: a picture needs its file,
// and a magicframe is the editor's own.
const addable = "rectangle, ellipse, diamond, text, line, arrow, freedraw, frame"

// otherTypes are names other tools have for a type.
var otherTypes = map[string]string{
	"circle": "ellipse", "oval": "ellipse", "box": "rectangle", "rect": "rectangle", "square": "rectangle", "node": "rectangle",
	"rhombus": "diamond", "decision": "diamond", "label": "text", "connector": "arrow", "edge": "arrow", "draw": "freedraw",
}

func unknownType(e object, i int) error {
	kind, ok := e["type"].(string)
	if !ok || kind == "" {
		return kernel.Invalid("shape %s has no type", shapeName(e, i)).WithFix("use one of: %s", addable)
	}
	near := otherTypes[strings.ToLower(kind)]
	if near == "" {
		near = kernel.Nearest(strings.ToLower(kind), shapeTypes)
	}
	err := kernel.Invalid("shape %s has an unknown type, %q", shapeName(e, i), firstOf(kind, maxFieldName))
	if near != "" {
		return err.WithFix("did you mean %q? Use one of: %s", near, addable)
	}
	return err.WithFix("use one of: %s", addable)
}

// notThere refuses a change of a shape the drawing doesn't have. list is
// where the change named it: set or remove.
func notThere(list, id string, ids map[string]object) error {
	if id == "" {
		return kernel.Invalid(`%s names a shape without its "id"`, list).WithFix("%s", idsFix(ids))
	}
	err := kernel.Invalid("%s: the drawing has no shape %s", list, quoted(id))
	if len(id) <= maxFieldName { // a longer one would be asked about with its end cut off
		if near := kernel.Nearest(id, sortedIDs(ids)); near != "" {
			return err.WithFix("did you mean %s? %s", quoted(near), idsFix(ids))
		}
	}
	return err.WithFix("%s", idsFix(ids))
}

// maxNamedIDs is how many of the drawing's ids an error lists.
const maxNamedIDs = 10

func idsFix(ids map[string]object) string {
	all := sortedIDs(ids)
	if len(all) == 0 {
		return `the drawing has no shapes yet; use "add"`
	}
	more := ""
	if len(all) > maxNamedIDs {
		all, more = all[:maxNamedIDs], ", …"
	}
	names := make([]string, len(all))
	for i, id := range all {
		names[i] = quoted(id)
	}
	return "its shapes are " + strings.Join(names, ", ") + more + "; opening the drawing lists them with their text"
}

func sortedIDs(ids map[string]object) []string {
	out := make([]string, 0, len(ids))
	for id := range ids {
		if id != "" {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

func quoted(id string) string { return shapeName(object{"id": id}, 0) }

// newID refuses an id a new shape can't have.
func newID(a object, i int, id string, ids map[string]object) error {
	if v, given := a["id"]; id == "" && given && v != "" {
		return kernel.Invalid(`"id" of shape %d in "add" must be text`, i+1).WithFix(`write it in quotes, such as "id": "box1"`)
	}
	if id == "" {
		return kernel.Invalid(`shape %d in "add" has an empty "id"`, i+1).WithFix("give each shape its own id")
	}
	if ids[id] != nil {
		return kernel.Invalid("add: there is already a shape %s", quoted(id)).
			WithFix(`change it with "set", or give the new shape an id of its own`)
	}
	return nil
}

// arrowEnds refuses an arrow that doesn't run between two shapes.
func arrowEnds(e object, ids map[string]object) error {
	const example = `an arrow between two shapes has both: {"id": "ar1", "type": "arrow", "from": "a1", "to": "b1"}`
	for _, end := range []string{"from", "to"} {
		id := str(e[end])
		if id == "" {
			return kernel.Invalid("arrow %s has no %q", shapeName(e, 0), end).WithFix("%s", example)
		}
		if ids[id] == nil {
			return kernel.Invalid("arrow %s: %q names no shape of this drawing: %s", shapeName(e, 0), end, quoted(id)).WithFix("%s", idsFix(ids))
		}
	}
	return nil
}

// arrowWords are fields other tools have for the ends of an arrow.
var arrowWords = map[string]string{
	"start": "from", "source": "from", "startId": "from", "fromId": "from", "begin": "from",
	"end": "to", "target": "to", "endId": "to", "toId": "to", "destination": "to",
}
