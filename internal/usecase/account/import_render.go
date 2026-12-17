package account

import (
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/template"
)

// renderImported rebuilds every rendered HTML field from its source data, so
// an archive cannot smuggle markup (a meta refresh, a style overlay) into
// viewers through stored HTML.
func (s *Service) renderImported(tables []Table) {
	defs := importedTemplateDefs(tables)
	for i := range tables {
		switch tables[i].Name {
		case "posts":
			for _, r := range tables[i].Rows {
				r["summary_html"] = s.renderSource(r["summary"])
			}
		case "questions":
			for _, r := range tables[i].Rows {
				r["text_html"] = s.renderSource(r["text"])
			}
		case "attachments":
			for _, r := range tables[i].Rows {
				s.renderImportedAttachment(r, defs)
			}
		}
	}
}

func (s *Service) renderSource(v any) string {
	md, _ := v.(string)
	if s.d.Renderer == nil || md == "" {
		return ""
	}
	return s.d.Renderer.Render(md)
}

func (s *Service) renderImportedAttachment(r Row, defs map[string]map[int]template.Definition) {
	name, _ := r["template"].(string)
	if name == "" {
		r["view"] = ""
		return
	}
	data, _ := r["data"].(string)
	d, ok := lookupImportedTemplate(defs, name, rowInt(r["version"]))
	if !ok || s.d.Renderer == nil || data == "" {
		r["view"] = ""
		return
	}
	view, err := d.Render(json.RawMessage(data), s.d.Renderer)
	if err != nil {
		// Never keep the archive's own view when its source cannot be
		// validated and rendered here.
		r["view"] = ""
		return
	}
	r["view"] = string(view)
}

// importedTemplateDefs parses the export's custom template versions, keyed by
// name and version.
func importedTemplateDefs(tables []Table) map[string]map[int]template.Definition {
	out := map[string]map[int]template.Definition{}
	for _, t := range tables {
		if t.Name != "templates" {
			continue
		}
		for _, r := range t.Rows {
			name, _ := r["name"].(string)
			raw, _ := r["definition"].(string)
			if name == "" || raw == "" {
				continue
			}
			d, err := template.ParseDefinition(json.RawMessage(raw))
			if err != nil {
				continue
			}
			v := rowInt(r["version"])
			if v <= 0 {
				v = 1
			}
			d.Version = v
			if out[name] == nil {
				out[name] = map[int]template.Definition{}
			}
			out[name][v] = d
		}
	}
	return out
}

func lookupImportedTemplate(defs map[string]map[int]template.Definition, name string, version int) (template.Definition, bool) {
	if d, ok := template.Builtin(name); ok && (version == 0 || version == template.BuiltinVersion) {
		if version == 0 {
			version = template.BuiltinVersion
		}
		d.Version = version
		return d, true
	}
	versions := defs[name]
	if len(versions) == 0 {
		return template.Definition{}, false
	}
	if version != 0 {
		d, ok := versions[version]
		return d, ok
	}
	best := 0
	for v := range versions {
		if v > best {
			best = v
		}
	}
	return versions[best], true
}

func rowInt(v any) int {
	switch x := v.(type) {
	case json.Number:
		n, err := x.Int64()
		if err != nil {
			return 0
		}
		return int(n)
	case int64:
		return int(x)
	case int:
		return x
	}
	return 0
}
