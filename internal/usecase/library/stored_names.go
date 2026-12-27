package library

import (
	"bytes"
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// StoredBlockNames keeps the files of older filled blocks usable in copies
// and exports. Most blocks need no decoding here.
func StoredBlockNames(data, view json.RawMessage) (json.RawMessage, json.RawMessage) {
	if mayHaveOldNames(data) {
		data = media.StoredNamesJSON(data, template.DataFiles(view, data))
	}
	if mayHaveOldNames(view) {
		view = media.StoredNamesJSON(view, template.ViewFiles(view))
	}
	return data, view
}

func mayHaveOldNames(raw json.RawMessage) bool {
	return bytes.Contains(raw, []byte(`"sha256"`)) && (bytes.Contains(raw, []byte(`\`)) || bytes.IndexFunc(raw, kernel.BreaksPlainLine) >= 0)
}
