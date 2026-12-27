package media

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// StoredName folds only characters older servers allowed. Never disguise a
// secret or make a name that was already invalid pass validation.
func StoredName(name string) string {
	if kernel.OneCleanLine(name) || len(name) > maxNameBytes || strings.ContainsRune(name, 0) || SecretFileName(name) {
		return name
	}
	clean := NameOnOneLine(name)
	if !SecretFileName(clean) {
		return clean
	}
	// For example, the underscore in id_rsa would make it a reserved name.
	return replaceBreaks(name, '+')
}

// CleanStoredNames updates a decoded list from storage or another server.
func CleanStoredNames(refs []FileRef) {
	for i := range refs {
		refs[i].Name = StoredName(refs[i].Name)
	}
}

type storedNameKey struct{ sha, name string }

// StoredNamesJSON cleans only known file references, not other name fields
// such as chart data. Keep unknown fields and the precision of JSON numbers.
func StoredNamesJSON(raw json.RawMessage, refs []FileRef) json.RawMessage {
	var names map[storedNameKey]string
	for _, f := range refs {
		if clean := StoredName(f.Name); clean != f.Name {
			if names == nil {
				names = make(map[storedNameKey]string)
			}
			names[storedNameKey{f.SHA256, f.Name}] = clean
		}
	}
	if len(names) == 0 || !json.Valid(raw) {
		return raw
	}
	var value any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&value) != nil {
		return raw
	}
	if !foldNames(value, names) {
		return raw
	}
	b, err := json.Marshal(value)
	if err != nil {
		return raw
	}
	return b
}

func foldNames(v any, names map[storedNameKey]string) bool {
	changed := false
	switch x := v.(type) {
	case map[string]any:
		sha, _ := x["sha256"].(string)
		name, _ := x["name"].(string)
		if clean, ok := names[storedNameKey{sha, name}]; ok {
			x["name"] = clean
			changed = true
		}
		for _, child := range x {
			if foldNames(child, names) {
				changed = true
			}
		}
	case []any:
		for _, child := range x {
			if foldNames(child, names) {
				changed = true
			}
		}
	}
	return changed
}
