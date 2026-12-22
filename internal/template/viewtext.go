package template

import (
	"encoding/json"
	"strings"
)

// ViewText is a View as plain text, for reading where nothing renders it:
// each slot's label, then the words in its value in order. Markdown stays
// as written; rendered HTML and file references are left out.
func ViewText(view json.RawMessage) string {
	var v View
	if json.Unmarshal(view, &v) != nil {
		return ""
	}
	var b strings.Builder
	for _, s := range v.Slots {
		var lines []string
		words(s.Value, &lines)
		if len(lines) == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		if s.Label != "" {
			b.WriteString(s.Label + "\n")
		}
		b.WriteString(strings.Join(lines, "\n") + "\n")
	}
	return b.String()
}

func words(v any, out *[]string) {
	switch x := v.(type) {
	case string:
		if strings.TrimSpace(x) != "" {
			*out = append(*out, x)
		}
	case []any:
		for _, e := range x {
			words(e, out)
		}
	case map[string]any:
		for _, k := range sortedKeys(x) {
			if k != "html" && k != "file" {
				words(x[k], out)
			}
		}
	}
}
