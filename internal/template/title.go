package template

import (
	"bytes"
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const titleProblem = "the title must be one line of 1 to 80 characters, " + unseenProblem

const unseenProblem = "without control, text direction or invisible characters"

// ViewTitle is the title a stored View has from the template or block it was
// made with, or "". The start of the View is enough (ViewTitleBytes): the
// title comes before the slots.
func ViewTitle(view []byte) string {
	dec := json.NewDecoder(bytes.NewReader(view))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return ""
	}
	for {
		key, err := dec.Token()
		if err != nil {
			return ""
		}
		value, err := dec.Token()
		if err != nil {
			return ""
		}
		if _, nested := value.(json.Delim); nested {
			return ""
		}
		if key == "title" {
			s, _ := value.(string)
			return cleanTitle(s)
		}
	}
}

// ViewTitleBytes is how much of a View holds its title, however it is escaped.
const ViewTitleBytes = 1200

// cleanTitle is a stored title as people read it, or "" for one that never was a title.
func cleanTitle(s string) string { return kernel.StoredCatalogTitle(s) }

// DefinitionTitle is the title in a stored definition of a template or block.
func DefinitionTitle(raw json.RawMessage) string {
	var d struct {
		Title string `json:"title"`
	}
	if json.Unmarshal(raw, &d) != nil {
		return ""
	}
	return cleanTitle(d.Title)
}
