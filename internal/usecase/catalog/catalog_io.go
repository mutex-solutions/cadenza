package catalog

import "encoding/json"

// Query filters the catalog by text, kind and group.
type Query struct {
	Q     string `json:"q,omitempty"`
	Kind  string `json:"kind,omitempty"`
	Group string `json:"group,omitempty"`
}

// List lists the six most recently used entries and all matches.
type List struct {
	Recent []Entry `json:"recent"`
	Items  []Entry `json:"items"`
}

// Entry describes the active version. HTML is for a script-free frame only.
type Entry struct {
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

// Item includes version history and the threads that use the item.
type Item struct {
	Entry      Entry           `json:"entry"`
	Definition json.RawMessage `json:"definition"`
	Versions   []Version       `json:"versions"`
	UsedIn     []Thread        `json:"used_in"`
	// UsedInMore says that UsedIn holds only the newest uses.
	UsedInMore bool    `json:"used_in_more,omitempty"`
	Blocks     []Block `json:"blocks,omitempty"`
	// Titles are the titles of the owner's blocks a template uses, by name.
	Titles map[string]string `json:"titles,omitempty"`
}

// Block is a block of a template that keeps an earlier version of it.
type Block struct {
	Name    string `json:"name"`
	Version int    `json:"version"`
	InUse   int    `json:"in_use"`
}

// Version includes the definition of the active, waiting and requested versions.
type Version struct {
	Version    int             `json:"version"`
	Source     string          `json:"source"`
	CreatedAt  string          `json:"created_at"`
	Definition json.RawMessage `json:"definition,omitempty"`
}

// Thread names a thread that uses this definition.
type Thread struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Check lists problems and addresses that cannot load in a block.
type Check struct {
	Entry      Entry           `json:"entry"`
	Problems   []string        `json:"problems,omitempty"`
	Warnings   []string        `json:"warnings,omitempty"`
	Definition json.RawMessage `json:"definition,omitempty"`
	Exists     bool            `json:"exists,omitempty"`

	blocks map[string]int // the versions of the owner's blocks a template uses
	// untitled is a definition that says nothing about a title, not even that it
	// has none: a new version then keeps the one in use.
	untitled bool
}
