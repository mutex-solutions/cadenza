package catalog

import (
	"encoding/json"
)

// TemplateList and TemplateInfo describe templates to agents.
type TemplateList struct {
	Templates []TemplateSummary `json:"templates"`
}

// TemplateSummary is one template in the catalog listing.
type TemplateSummary struct {
	Kind  string `json:"kind,omitempty"`
	Group string `json:"group,omitempty"`

	Name    string `json:"name"`
	Title   string `json:"title,omitempty"` // what people call it
	Version int    `json:"version"`
	UseFor  string `json:"use_for"`
	Source  string `json:"source"` // builtin, agent, owner
}

// TemplateInfo is the full definition plus guide and example.
type TemplateInfo struct {
	Kind  string `json:"kind,omitempty"`
	Group string `json:"group,omitempty"`

	Name string `json:"name"`
	// Title is here and not in the definition: a CLI before v0.3.17 refuses a
	// definition with a field it doesn't know.
	Title      string          `json:"title,omitempty"`
	Version    int             `json:"version"`
	Source     string          `json:"source"`
	Definition json.RawMessage `json:"definition"`
	Guide      string          `json:"guide"`
	Example    json.RawMessage `json:"example"`

	Blocks []TemplateBlock `json:"blocks,omitempty"`
	// Waiting is the version that waits for the owner's choice.
	Waiting int `json:"waiting,omitempty"`
}

// TemplateBlock gives the fields of a block of which the template keeps
// another version than the one in use.
type TemplateBlock struct {
	Name       string          `json:"name"`
	Version    int             `json:"version"`
	Definition json.RawMessage `json:"definition"`
}

// MakeTemplateOutput is the template an agent just added.
type MakeTemplateOutput struct {
	Kind  string `json:"kind,omitempty"`
	Waits bool   `json:"waits"`

	Name    string `json:"name"`
	Version int    `json:"version"`
	Created bool   `json:"created"` // false when this added a version to an existing name
}
