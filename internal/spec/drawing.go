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
	Hidden    bool   `json:"hidden,omitempty"`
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

// DrawInput changes individual shapes in the named version.
type DrawInput struct {
	BaseVersion int              `json:"base_version"`
	Add         []map[string]any `json:"add,omitempty"`
	Set         []map[string]any `json:"set,omitempty"`
	Remove      []string         `json:"remove,omitempty"`
}
