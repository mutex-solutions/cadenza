package cli

import (
	"sort"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// postFiles are the files a post shows, each once: its file attachments and
// the files its templates show, sorted by name. Two files with the same name get the start of their hash in front,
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
		for _, f := range template.ViewFiles(at.Data) {
			add(f)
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
