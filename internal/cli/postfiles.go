package cli

import (
	"encoding/json"
	"sort"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// postFiles are the files a post shows, each once: its file attachments and
// the files inside its templates' data (any object with a sha256), sorted by
// name. Two files with the same name get the start of their hash in front,
// so one never overwrites the other when saved.
func postFiles(p spec.PostView) []media.FileRef {
	seen := map[string]bool{}
	var out []media.FileRef
	add := func(f media.FileRef) {
		if !media.ValidSHA256(f.SHA256) || seen[f.SHA256] {
			return
		}
		seen[f.SHA256] = true
		out = append(out, f)
	}
	for _, at := range p.Attachments {
		if at.File != nil {
			add(*at.File)
		}
		var v any
		if len(at.Data) > 0 && json.Unmarshal(at.Data, &v) == nil {
			walkFiles(v, add)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name || (out[i].Name == out[j].Name && out[i].SHA256 < out[j].SHA256)
	})
	names := map[string]int{}
	for _, f := range out {
		names[f.Name]++
	}
	for i := range out {
		if names[out[i].Name] > 1 {
			out[i].Name = out[i].SHA256[:8] + "-" + out[i].Name
		}
	}
	return out
}

// walkFiles calls add for every file reference in template data.
func walkFiles(v any, add func(media.FileRef)) {
	switch x := v.(type) {
	case map[string]any:
		if sha, ok := x["sha256"].(string); ok {
			name, _ := x["name"].(string)
			add(media.FileRef{SHA256: sha, Name: name})
			return
		}
		for _, child := range x {
			walkFiles(child, add)
		}
	case []any:
		for _, child := range x {
			walkFiles(child, add)
		}
	}
}
