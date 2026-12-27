package drawing

import (
	"encoding/json"
	"strconv"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const (
	maxValues     = 800_000
	maxRootFields = 5_000
	maxObjects    = 60_000
	maxFields     = 180_000
	maxListItems  = 180_000
)

type sceneCost struct {
	values, objects, fields, longestList, rootCommas int
}

// Scan before expanding JSON into maps and slices. A point takes a few
// numbers, not a map. Limit each list separately so strokes don't add up.
// Unmarshal still checks syntax; check numbers even in raw extensions.
func (c *sceneCost) scan(b []byte) error {
	var stack []int // commas at each depth; fields have their own limit too
	for i := 0; i < len(b); i++ {
		n := len(stack)
		switch b[i] {
		case ' ', '\r', '\t', '\n':
			continue
		case ',':
			if n > 0 {
				stack[n-1]++
				c.longestList = max(c.longestList, stack[n-1]+1)
			}
			continue
		case ':':
			c.values-- // object keys aren't values
			c.fields++
			continue
		case '}', ']':
			if n == 0 {
				return kernel.Invalid("invalid drawing file")
			}
			if n == 1 {
				c.rootCommas = stack[0]
			}
			stack = stack[:n-1]
			continue
		case '{', '[':
			if n == 10_000 { // encoding/json's maximum nesting depth
				return kernel.Invalid("the drawing is nested too deeply")
			}
			if b[i] == '{' {
				c.objects++
			}
			stack = append(stack, 0)
		default:
			end, err := scalarEnd(b, i)
			if err != nil {
				return err
			}
			i = end
		}
		c.values++
	}
	return nil
}

func scalarEnd(b []byte, i int) (int, error) {
	switch b[i] {
	case '"':
		return stringEnd(b, i), nil
	case 't', 'n':
		return i + 3, nil
	case 'f':
		return i + 4, nil
	}
	start := i
	for i+1 < len(b) && numberByte(b[i+1]) {
		i++
	}
	if _, err := strconv.ParseFloat(string(b[start:i+1]), 64); err != nil {
		return 0, kernel.Invalid("invalid number in drawing")
	}
	return i, nil
}

func stringEnd(b []byte, i int) int {
	for i++; i < len(b); i++ {
		if b[i] == '"' {
			break
		}
		if b[i] == '\\' {
			i++
		}
	}
	return i
}

func numberByte(c byte) bool {
	return c >= '0' && c <= '9' || c == '-' || c == '+' || c == '.' || c == 'E' || c == 'e'
}

func (c sceneCost) checkFields() error {
	switch {
	case c.fields > maxFields:
		return kernel.Invalid("too many fields in the drawing (limit 180,000)")
	case c.longestList > maxListItems:
		return kernel.Invalid("too many items in one drawing list (limit 180,000)")
	}
	return nil
}

func (c sceneCost) large() bool {
	return c.values > maxListItems || c.objects > maxObjects
}

// Small scenes can go straight to json.Unmarshal. In larger scenes, leave
// extensions and point arrays as raw JSON so an edit doesn't build a second
// tree of data that it only needs to copy.
func withinBudget(b []byte) (*largeScene, error) {
	var all sceneCost
	if err := all.scan(b); err != nil {
		return nil, err
	}
	if all.rootCommas >= maxRootFields {
		return nil, kernel.Invalid("too many top-level fields in the drawing (limit 5,000)")
	}
	if all.values > maxValues {
		return nil, kernel.Invalid("too many values in the drawing (limit 800,000)")
	}
	if !all.large() {
		return nil, nil
	}
	var scene largeScene
	if json.Unmarshal(b, &scene.fields) != nil {
		return nil, kernel.Invalid("invalid drawing file")
	}
	return &scene, scene.prepare()
}

type largeScene struct {
	fields map[string]json.RawMessage
	shapes []map[string]json.RawMessage
}

// Count all keys and list lengths, but only charge for maps we expand.
func (s *largeScene) prepare() error {
	var cost sceneCost
	if err := cost.scan(s.fields["elements"]); err != nil {
		return err
	}
	if cost.rootCommas >= MaxShapes {
		return kernel.Invalid("a drawing needs a list of up to 5,000 shapes")
	}
	if err := cost.checkFields(); err != nil {
		return err
	}
	if cost.large() {
		if json.Unmarshal(s.fields["elements"], &s.shapes) != nil {
			return kernel.Invalid("invalid drawing shapes")
		}
		objects, err := s.shapeObjects()
		if err != nil {
			return err
		}
		cost.objects = objects
	}
	for _, name := range []string{"type", "files"} {
		if err := cost.scan(s.fields[name]); err != nil {
			return err
		}
	}
	if cost.objects > maxObjects {
		return kernel.Invalid("too many objects in the drawing (limit 60,000)")
	}
	return cost.checkFields()
}

// Only bindings need their nested data for editing. Other lists and objects
// (including pen points) travel unchanged, even when the shape moves.
func binding(name string) bool {
	return name == "boundElements" || name == "startBinding" || name == "endBinding"
}

func (s *largeScene) shapeObjects() (int, error) {
	var bindings sceneCost
	for _, shape := range s.shapes {
		for name, raw := range shape {
			if binding(name) {
				if err := bindings.scan(raw); err != nil {
					return 0, err
				}
			}
		}
	}
	return len(s.shapes) + bindings.objects, nil
}

func decode(b []byte, doc *object) error {
	scene, err := withinBudget(b)
	if err != nil {
		return err
	}
	if scene == nil {
		if json.Unmarshal(b, doc) != nil {
			return kernel.Invalid("invalid drawing file")
		}
		return nil
	}
	if scene.shapes != nil {
		delete(scene.fields, "elements")
	}
	*doc, err = decodeFields(scene.fields, func(name string, _ json.RawMessage) bool {
		return name == "elements" || name == "files" || name == "type"
	})
	if err != nil || scene.shapes == nil {
		return err
	}
	els := make([]any, len(scene.shapes))
	for i, shape := range scene.shapes {
		els[i], err = decodeFields(shape, func(name string, raw json.RawMessage) bool {
			return binding(name) || raw[0] != '{' && raw[0] != '['
		})
		if err != nil {
			return err
		}
	}
	(*doc)["elements"] = els
	return nil
}

func decodeFields(fields map[string]json.RawMessage, expand func(string, json.RawMessage) bool) (object, error) {
	out := make(object, len(fields))
	for name, raw := range fields {
		var v any = raw
		if expand(name, raw) && json.Unmarshal(raw, &v) != nil {
			return nil, kernel.Invalid("invalid drawing file")
		}
		out[name] = v
	}
	return out, nil
}
