package spec

import (
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// FilledFile is a stored web page ready to attach to a note.
type FilledFile = media.FileRef

// CatalogQuery filters the catalog by text, kind and group.
type CatalogQuery struct {
	Q     string `json:"q,omitempty"`
	Kind  string `json:"kind,omitempty"`
	Group string `json:"group,omitempty"`
}

// CatalogList lists the six most recently used entries and all matches.
type CatalogList struct {
	Recent []CatalogEntry `json:"recent"`
	Items  []CatalogEntry `json:"items"`
}

// CatalogEntry describes the active version. HTML is for a script-free frame only.
type CatalogEntry struct {
	Kind           string `json:"kind"`
	Name           string `json:"name"`
	Title          string `json:"title,omitempty"`
	Version        int    `json:"version"`
	Group          string `json:"group"`
	Source         string `json:"source"`
	UseFor         string `json:"use_for"`
	WaitingVersion int    `json:"waiting_version,omitempty"`
	Missing        string `json:"missing,omitempty"`
	HTML           string `json:"html,omitempty"`
}

// CatalogItemQuery asks for the definition of one earlier version as well.
type CatalogItemQuery struct {
	Version int `json:"version,omitempty"`
}

// CatalogItem includes version history and the threads that use the item.
type CatalogItem struct {
	Entry      CatalogEntry     `json:"entry"`
	Definition json.RawMessage  `json:"definition"`
	Versions   []CatalogVersion `json:"versions"`
	UsedIn     []CatalogThread  `json:"used_in"`
	// UsedInMore says that more artifacts use it: UsedIn holds the 100 newest.
	UsedInMore bool           `json:"used_in_more,omitempty"`
	Blocks     []CatalogBlock `json:"blocks,omitempty"`
	// Titles are the titles of your own blocks a template uses, by name.
	Titles map[string]string `json:"titles,omitempty"`
}

// CatalogBlock is a block of a template that keeps an earlier version of it.
type CatalogBlock struct {
	Name    string `json:"name"`
	Version int    `json:"version"`
	InUse   int    `json:"in_use"`
}

// CatalogVersion includes the definition of the active, waiting and requested versions.
type CatalogVersion struct {
	Version    int             `json:"version"`
	Source     string          `json:"source"`
	CreatedAt  string          `json:"created_at"`
	Definition json.RawMessage `json:"definition,omitempty"`
}

// CatalogThread names a thread that uses this definition.
type CatalogThread struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// CatalogUseInput selects an existing version for future pages.
type CatalogUseInput struct {
	Version int `json:"version"`
}

// CatalogPasteInput optionally replaces the pasted name and title before
// checking. An empty title takes the pasted one away.
type CatalogPasteInput struct {
	Text  string  `json:"text"`
	Name  string  `json:"name,omitempty"`
	Title *string `json:"title,omitempty"`
}

// CatalogCheck lists problems and addresses that cannot load in a block.
type CatalogCheck struct {
	Entry      CatalogEntry    `json:"entry"`
	Problems   []string        `json:"problems,omitempty"`
	Warnings   []string        `json:"warnings,omitempty"`
	Definition json.RawMessage `json:"definition,omitempty"`
	// Exists says that one of yours has this name already.
	Exists bool `json:"exists,omitempty"`
}

// PagePreviewInput fills a page without storing it.
type PagePreviewInput struct {
	Template string          `json:"template"`
	Data     json.RawMessage `json:"data"`
}

// PagePreview maps each generated file hash in the view to its HTML.
type PagePreview struct {
	View json.RawMessage   `json:"view"`
	HTML map[string]string `json:"html,omitempty"`
}

// PageNewInput sets a page's content and initial access.
type PageNewInput struct {
	Template  string          `json:"template"`
	Data      json.RawMessage `json:"data"`
	Title     string          `json:"title,omitempty"`
	RetryID   string          `json:"retry_id,omitempty"`
	Rule      string          `json:"rule,omitempty"`
	MachineID string          `json:"machine_id,omitempty"`
	// Hidden: agents don't see that the page exists. With rule "owner" and
	// without hidden it is hidden, as a new note is; say false to list it.
	Hidden *bool `json:"hidden,omitempty"`
}

// PageSaveInput either replaces the data or adds a block, never both.
type PageSaveInput struct {
	// SaveID is one id for each form somebody saves from, sent with every try:
	// a try whose answer was lost is then found, not taken for someone else's.
	SaveID      string          `json:"save_id,omitempty"`
	BaseVersion int             `json:"base_version"`
	Data        json.RawMessage `json:"data,omitempty"`
	Add         *PageAdd        `json:"add,omitempty"`
}

// PageAdd inserts a block before the zero-based slot At.
type PageAdd struct {
	At    int             `json:"at"`
	Block string          `json:"block"`
	Data  json.RawMessage `json:"data"`
}

// BlockFillInput supplies the fields for a note attachment.
type BlockFillInput struct {
	Data json.RawMessage `json:"data"`
}
