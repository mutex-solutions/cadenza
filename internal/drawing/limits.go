package drawing

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

func tooManyShapes(n int) error {
	return kernel.Invalid("this drawing has %s shapes, and a drawing can have up to 5,000", thousands(n))
}

// TooManyPictures says how many pictures a drawing has.
func TooManyPictures(n int) error {
	return kernel.Invalid("this drawing has %s pictures, and a drawing can have up to %d", thousands(n), MaxImages)
}

func tooLarge(what string, size, limit int) error {
	return kernel.Invalid("%s %s", what, media.Over(int64(size), int64(limit)))
}

func thousands(n int) string {
	if n < 1000 {
		return strconv.Itoa(n)
	}
	return fmt.Sprintf("%s,%03d", thousands(n/1000), n%1000)
}

// filledIn are the fields the web app leaves out of a large drawing, with the
// value the editor fills in (lean in shapes.ts). Null is left out as well.
var filledIn = map[string]string{
	"angle": "0", "fillStyle": `"solid"`, "strokeWidth": "2", "strokeStyle": `"solid"`, "roughness": "1", "opacity": "100",
	"strokeColor": `"#1e1e1e"`, "backgroundColor": `"transparent"`, "isDeleted": "false", "locked": "false",
	"groupIds": "[]", "boundElements": "[]", "textAlign": `"left"`, "verticalAlign": `"top"`, "autoResize": "true",
	"scale": "[1,1]", "seed": "1", "version": "1",
}

// writtenOut is what the editor adds to a shape that hasn't got it, in bytes.
var writtenOut = map[string]int{"id": 28, "x": 8, "y": 8, "width": 30, "height": 30}

// textWrittenOut is writtenOut for a text (mend in shapes.ts). A size or line
// height that isn't above 0 is written anew as well.
var textWrittenOut = map[string]int{"fontSize": 14, "fontFamily": 15, "lineHeight": 32}

// headWrittenOut is an arrow's endArrowhead, which the editor always writes.
const headWrittenOut = 23

// CheckSavable is for a drawing an agent writes. The editor writes each shape
// out in full, so a file that fits here could be one its human can never save.
func (s Scene) CheckSavable(size int) error {
	const most = 170 // bytes the editor adds to one shape at the most
	if size+most*len(s.elements) <= MaxScene {
		return nil
	}
	files, err := json.Marshal(s.doc["files"])
	if err != nil {
		return kernel.Invalid("invalid drawing file")
	}
	total := 100 + len(files)
	for _, e := range s.elements {
		n, err := savedSize(e)
		if err != nil {
			return err
		}
		total += n
	}
	if total > MaxScene {
		return tooLarge("this drawing, as the editor saves it,", total, MaxScene)
	}
	return nil
}

func savedSize(e object) (int, error) {
	if e["isDeleted"] == true {
		return 0, nil
	}
	n := 3 + addedSize(e)
	for name, v := range e {
		switch name {
		case "index", "versionNonce", "updated":
			continue
		case "originalText":
			if v == e["text"] {
				continue
			}
		}
		if v == nil {
			continue
		}
		b, err := json.Marshal(v)
		if err != nil {
			return 0, kernel.Invalid("invalid drawing file")
		}
		if string(b) != filledIn[name] {
			n += len(name) + len(b) + 4
		}
	}
	return n, nil
}

// addedSize is how much the editor writes that the shape hasn't got.
func addedSize(e object) int {
	n := 0
	for name, bytes := range writtenOut {
		if e[name] == nil {
			n += bytes
		}
	}
	switch e["type"] {
	case "text":
		for name, bytes := range textWrittenOut {
			if size, number := e[name].(float64); e[name] == nil || number && size <= 0 {
				n += bytes
			}
		}
	case "arrow":
		if e["endArrowhead"] == nil {
			n += headWrittenOut
		}
	}
	return n
}
