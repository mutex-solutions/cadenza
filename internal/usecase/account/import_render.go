package account

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// renderImported rebuilds every rendered HTML field from its source data, so
// an archive cannot smuggle markup (a meta refresh, a style overlay) into
// viewers through stored HTML. Rendering is the costly part of an import:
// each field is held to the posting limits, the HTML to maxRenderedBytes,
// and it stops with ctx.
func (s *Service) renderImported(ctx context.Context, tables []Table) error {
	defs := importedTemplateDefs(tables)
	attached := importedFiles(tables)
	left := int64(maxRenderedBytes)
	for i := range tables {
		col, src := "", ""
		switch tables[i].Name {
		case "posts":
			col, src = "summary_html", "summary"
		case "questions":
			col, src = "text_html", "text"
		case "attachments":
		default:
			continue
		}
		for _, r := range tables[i].Rows {
			if ctx.Err() != nil {
				return stopped(ctx)
			}
			if col == "" {
				s.renderImportedAttachment(r, defs)
				view, _ := r["view"].(string)
				left -= int64(len(view))
			} else {
				id, _ := r["id"].(string)
				limit := maxImportedText
				if tables[i].Name == "posts" && ownerPost(r) {
					limit = library.MaxCanvasBody
				}
				html, err := s.renderSource(tables[i].Name, r[src], limit, attached[id])
				if err != nil {
					return err
				}
				r[col] = html
				left -= int64(len(html))
			}
			if left < 0 {
				return errTooLarge()
			}
		}
	}
	return nil
}

// ownerPost reports whether a posts row is the owner's own (a canvas, or an
// artifact opened from a file) rather than an agent's.
func ownerPost(r Row) bool {
	session, _ := r["session_id"].(string)
	return session == ""
}

// importedFiles are the files attached to each post, by post id and in their
// order, so its text can point at them as it did where it was published.
func importedFiles(tables []Table) map[string][]media.FileRef {
	type attached struct {
		index int
		file  media.FileRef
	}
	byPost := map[string][]attached{}
	for _, t := range tables {
		if t.Name != "attachments" {
			continue
		}
		for _, r := range t.Rows {
			post, _ := r["post_id"].(string)
			raw, _ := r["file"].(string)
			var f media.FileRef
			if json.Unmarshal([]byte(raw), &f) == nil && media.ValidSHA256(f.SHA256) {
				byPost[post] = append(byPost[post], attached{rowInt(r["idx"]), f})
			}
		}
	}
	out := make(map[string][]media.FileRef, len(byPost))
	for post, files := range byPost {
		slices.SortStableFunc(files, func(a, b attached) int { return cmp.Compare(a.index, b.index) })
		for _, f := range files {
			out[post] = append(out[post], f.file)
		}
	}
	return out
}

func (s *Service) renderSource(table string, v any, limit int, files []media.FileRef) (string, error) {
	md, _ := v.(string)
	if s.d.Renderer == nil || md == "" {
		return "", nil
	}
	if len(md) > limit && utf8.RuneCountInString(md) > limit {
		return "", kernel.Invalid("the export is damaged: a %s row has more than %d characters of text", table, limit).
			WithFix("export it again from the server it came from")
	}
	return library.RenderWithFiles(s.d.Renderer, md, files), nil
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
