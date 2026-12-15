package sqlstore

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// MaxBlockNames caps a thread's block names, which search reads: past it a
// thread keeps the names it has.
const MaxBlockNames = 2000

// AttachmentNames is what one attachment adds to its thread's block names:
// its template, the template's slot names (the keys of its data, in order)
// and its file's name. Migration 4 back-fills the same in SQL.
func AttachmentNames(a library.Attachment) string {
	parts := []string{a.Template}
	parts = append(parts, objectKeys(a.Data)...)
	if a.File != nil {
		parts = append(parts, a.File.Name)
	}
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

// objectKeys lists a JSON object's top-level keys in order; anything else,
// valid or not, has none.
func objectKeys(data []byte) []string {
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil
	}
	var keys []string
	for dec.More() {
		t, err := dec.Token()
		k, ok := t.(string)
		if err != nil || !ok {
			return keys
		}
		keys = append(keys, k)
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return keys
		}
	}
	return keys
}

// MergeBlockNames adds each set of names that current does not hold yet,
// in order, and reports whether anything was added. A set counts as held
// when it appears whole, between spaces.
func MergeBlockNames(current string, sets []string) (string, bool) {
	out := current
	for _, s := range sets {
		if s == "" || strings.Contains(" "+out+" ", " "+s+" ") {
			continue
		}
		next := strings.TrimSpace(out + " " + s)
		if len(next) > MaxBlockNames {
			break
		}
		out = next
	}
	return out, out != current
}
