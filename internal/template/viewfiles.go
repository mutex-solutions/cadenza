package template

import (
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// ViewFiles are the stored files a View's blocks point to: every
// {"file": {"sha256": …}} in it, once each, in order. A server receiving a
// copy needs them without the template, which may be another server's.
func ViewFiles(view json.RawMessage) []media.FileRef {
	var v any
	if json.Unmarshal(view, &v) != nil {
		return nil
	}
	var out []media.FileRef
	seen := map[string]bool{}
	var walk func(any)
	walk = func(x any) {
		switch t := x.(type) {
		case map[string]any:
			if f, ok := t["file"].(map[string]any); ok {
				var ref media.FileRef
				if b, err := json.Marshal(f); err == nil && json.Unmarshal(b, &ref) == nil && ref.SHA256 != "" && !seen[ref.SHA256] {
					seen[ref.SHA256] = true
					out = append(out, ref)
				}
			}
			for _, k := range sortedKeys(t) {
				walk(t[k])
			}
		case []any:
			for _, e := range t {
				walk(e)
			}
		}
	}
	walk(v)
	return out
}
