package spec

import "github.com/mutex-solutions/cadenza/internal/media"

// DrawingViews holds the pictures made by the editor and their bounds in scene units.
type DrawingViews struct {
	PNG     media.FileRef `json:"png"`
	SVG     media.FileRef `json:"svg"`
	SVGDark media.FileRef `json:"svg_dark"`
	Box     []float64     `json:"box"`
}

// DrawingInput describes a scene and the files uploaded for it.
type DrawingInput struct {
	DrawingViews
	File   media.FileRef   `json:"file"`
	Inside []media.FileRef `json:"inside,omitempty"`
}

// DrawingNewInput adds the first version and sets its audience.
type DrawingNewInput struct {
	DrawingInput
	Title     string `json:"title,omitempty"`
	RetryID   string `json:"retry_id,omitempty"`
	Rule      string `json:"rule,omitempty"`
	MachineID string `json:"machine_id,omitempty"`
	// Hidden: agents don't see that the drawing exists. With rule "owner" and
	// without hidden it is hidden, as a new note is; say false to list it.
	Hidden *bool `json:"hidden,omitempty"`
}

// DrawingSaveInput names the version the editor started from.
type DrawingSaveInput struct {
	DrawingInput
	BaseVersion int    `json:"base_version"`
	SaveID      string `json:"save_id,omitempty"`
}

// DrawingPicturesInput adds missing pictures without making a version.
type DrawingPicturesInput struct {
	DrawingViews
	Version int `json:"version"`
}

// DrawExample is a change to a drawing that has the shapes a1 and old1.
// `cadenza draw --help` shows it.
const DrawExample = `{"add": [{"id": "b1", "type": "ellipse", "x": 320, "y": 0, "width": 160, "height": 80, "text": "Quay"}, ` +
	`{"id": "ar1", "type": "arrow", "from": "a1", "to": "b1"}], "set": [{"id": "a1", "x": 10, "text": "Harbour"}], "remove": ["old1"]}`

// DrawExampleShort is a smaller one for the MCP tool: every session pays for
// the tool list.
const DrawExampleShort = `{"add":[{"id":"c","type":"arrow","from":"a","to":"b"}],"set":[{"id":"a","x":9}]}`

// DrawTypes are the types a shape can be added with.
const DrawTypes = "rectangle, ellipse, diamond, text, line, arrow, freedraw, frame"

// DrawInput changes individual shapes in the named version.
type DrawInput struct {
	BaseVersion int              `json:"base_version"`
	Add         []map[string]any `json:"add,omitempty"`
	Set         []map[string]any `json:"set,omitempty"`
	Remove      []string         `json:"remove,omitempty"`
}
