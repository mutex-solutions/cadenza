package drawing

import (
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// shapeFields are the fields Excalidraw gives its shapes, and the from and to
// of an arrow that an edit may use instead of bindings.
var shapeFields = []string{
	"id", "type", "x", "y", "width", "height", "angle", "strokeColor", "backgroundColor", "fillStyle", "strokeWidth",
	"strokeStyle", "roundness", "roughness", "opacity", "seed", "version", "versionNonce", "index", "isDeleted", "groupIds",
	"frameId", "boundElements", "updated", "link", "locked", "customData",
	"text", "originalText", "fontSize", "fontFamily", "textAlign", "verticalAlign", "containerId", "autoResize", "lineHeight",
	"points", "lastCommittedPoint", "startBinding", "endBinding", "startArrowhead", "endArrowhead", "elbowed", "fixedSegments",
	"startIsSpecial", "endIsSpecial", "polygon", "pressures", "simulatePressure",
	"fileId", "status", "scale", "crop", "name",
	"from", "to",
}

// maxFieldName is the longest field name compared with the known ones.
const maxFieldName = 40

// checkFields refuses a field that neither Excalidraw nor the shape has:
// stored, it would look like a change that worked. id names the shape.
func checkFields(id string, change, shape object) error {
	unknown, found := "", false
	for name := range change {
		if _, has := shape[name]; has || slices.Contains(shapeFields, name) {
			continue
		}
		if !found || name < unknown { // the same one every time
			unknown, found = name, true
		}
	}
	if !found {
		return nil
	}
	err := kernel.Invalid("a shape has no field %q (in %s)", firstOf(unknown, maxFieldName), firstOf(printableID(id), maxShortText))
	if end := arrowWords[unknown]; end != "" {
		return err.WithFix(`an arrow runs between two shapes with "from" and "to", their ids; use %q`, end)
	}
	if len(unknown) <= maxFieldName {
		if near := kernel.Nearest(unknown, shapeFields); near != "" {
			return err.WithFix("did you mean %s?", near)
		}
	}
	return err.WithFix("use Excalidraw's names, such as x, width, text, strokeColor and backgroundColor")
}
