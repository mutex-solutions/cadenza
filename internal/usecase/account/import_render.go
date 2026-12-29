package account

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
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
	attached, notes, brought := importedFiles(tables), importedNotes(tables), broughtFiles(tables)
	left := int64(maxRenderedBytes)
	for _, t := range tables {
		if t.Name != "posts" && t.Name != "questions" && t.Name != "attachments" {
			continue
		}
		for _, r := range t.Rows {
			if ctx.Err() != nil {
				return stopped(ctx)
			}
			n, err := 0, error(nil)
			switch t.Name {
			case "posts":
				n, err = s.renderImportedPost(r, attached, notes)
			case "questions":
				n, err = s.renderImportedQuestion(r)
			default:
				s.renderImportedAttachment(r, defs)
				s.leaveOutMissing(r, brought)
				view, _ := r["view"].(string)
				n = len(view)
			}
			if err != nil {
				return err
			}
			if left -= int64(n); left < 0 {
				return errTooLarge()
			}
		}
	}
	return nil
}

// ownerPost reports whether a posts row is the owner's own, not an agent's.
func ownerPost(r Row) bool {
	session, _ := r["session_id"].(string)
	return session == ""
}

// importedNotes are the ids of the canvases.
func importedNotes(tables []Table) map[string]bool {
	out := map[string]bool{}
	for _, t := range tables {
		if t.Name != "threads" {
			continue
		}
		for _, r := range t.Rows {
			if kind, _ := r["kind"].(string); kind == librarydomain.KindCanvas {
				id, _ := r["id"].(string)
				out[id] = true
			}
		}
	}
	return out
}

// importedFiles are the files attached to each post, by post id, in order.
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

// renderImportedPost makes a post's HTML from its text and the files attached
// to it, and returns how many bytes that is.
func (s *Service) renderImportedPost(r Row, attached map[string][]media.FileRef, notes map[string]bool) (int, error) {
	id, _ := r["id"].(string)
	md, _ := r["summary"].(string)
	limit := maxImportedText
	if ownerPost(r) {
		limit = library.MaxCanvasBody
	}
	if err := checkLength("posts", md, limit); err != nil {
		return 0, err
	}
	html := ""
	if s.d.Renderer != nil && md != "" {
		render := library.RenderWithFiles
		thread, _ := r["thread_id"].(string)
		was, _ := r["summary_html"].(string)
		if _, note := library.ShownHTML(was); note || notes[thread] {
			render = library.NoteHTML
		}
		html = render(s.d.Renderer, md, attached[id])
	}
	r["summary_html"] = html
	return len(html), nil
}

func checkLength(table, md string, limit int) error {
	if len(md) > limit && utf8.RuneCountInString(md) > limit {
		return kernel.Invalid("the export is damaged: a %s row has more than %d characters of text", table, limit).
			WithFix("export it again from the server it came from")
	}
	return nil
}

// renderImportedQuestion makes a question's HTML from its text and its
// details, as asking it did, and returns how many bytes that is.
func (s *Service) renderImportedQuestion(r Row) (int, error) {
	text, _ := r["text"].(string)
	stored, _ := r["details"].(string)
	var d library.QuestionDetail
	if stored != "" {
		if err := json.Unmarshal([]byte(stored), &d); err != nil {
			return 0, kernel.Invalid("the export is damaged: a question's details cannot be read").
				WithFix("export it again from the server it came from")
		}
	}
	for _, md := range []string{text, d.Proposal, d.Reason, d.Recommend} {
		if err := checkLength("questions", md, maxImportedText); err != nil {
			return 0, err
		}
	}
	html := ""
	if s.d.Renderer == nil || text == "" {
		d.AskHTML, d.ProposalHTML = "", ""
	} else {
		d, html = library.RenderQuestion(s.d.Renderer, text, d)
	}
	r["text_html"] = html
	if stored == "" {
		return len(html), nil
	}
	details, err := json.Marshal(d)
	if err != nil {
		return 0, kernel.Internal(err, "encode question details")
	}
	r["details"] = string(details)
	return len(html) + len(details), nil
}

// renderImportedAttachment makes the view of a filled template again, and
// keeps the name of its template as the view has it.
func (s *Service) renderImportedAttachment(r Row, defs map[string]map[int]template.Definition) {
	s.renderImportedView(r, defs)
	name, _ := r["template"].(string)
	r["template"] = template.CleanViewName(name)
}

func (s *Service) renderImportedView(r Row, defs map[string]map[int]template.Definition) {
	name, _ := r["template"].(string)
	if name == "" {
		r["view"] = ""
		return
	}
	// An inserted block belongs to the saved view, not the template
	// definition. Never re-fill it with a different version on import.
	shown, _ := r["view"].(string)
	var v template.View
	if json.Unmarshal([]byte(shown), &v) == nil && slices.ContainsFunc(v.Slots, func(slot template.ViewSlot) bool { return slot.Added }) {
		r["view"] = s.renderShown(name, rowInt(r["version"]), []byte(shown))
		return
	}
	data, _ := r["data"].(string)
	if name == template.LayoutName && s.d.Renderer != nil && data != "" {
		if l, err := template.ParseLayout(json.RawMessage(data)); err == nil {
			if view, err := l.Render(s.d.Renderer); err == nil {
				r["view"] = string(view)
				return
			}
		}
	}
	d, ok := lookupImportedTemplate(defs, name, rowInt(r["version"]))
	if ok && s.d.Renderer != nil && data != "" {
		if view, err := d.Render(json.RawMessage(data), template.AsWritten(s.d.Renderer, json.RawMessage(shown))); err == nil {
			r["view"] = string(view)
			return
		}
	}
	r["view"] = s.renderShown(name, rowInt(r["version"]), json.RawMessage(shown))
}

// leaveOutMissing takes out of a filled template the files the export doesn't
// bring that show only now: what its data points to depends on the blocks of
// its template, and the archive's own view can name others.
func (s *Service) leaveOutMissing(r Row, brought map[string]bool) {
	missing := map[string]bool{}
	for _, sha := range lacking("attachments", r, brought) {
		missing[sha] = true
	}
	if len(missing) == 0 {
		return
	}
	pruneAttachments([]Row{r}, missing)
	name, _ := r["template"].(string)
	view, _ := r["view"].(string)
	r["view"] = s.renderShown(name, rowInt(r["version"]), json.RawMessage(view))
}

// renderShown makes the view of a filled template again from the archive's
// own, for one whose definition isn't in the export (it was opened from a
// file) or no longer fits its data (a file is missing). Only the Markdown and
// plain values of a view of that template are kept, never its HTML; "" if it
// isn't one.
func (s *Service) renderShown(name string, version int, shown json.RawMessage) string {
	if s.d.Renderer == nil || len(shown) == 0 {
		return ""
	}
	source, err := template.WithoutHTML(shown)
	if err != nil || len(source) > maxViewSource {
		return ""
	}
	var v template.View
	if json.Unmarshal(source, &v) != nil || v.Template != name || v.Version != version {
		return ""
	}
	view, err := template.Rerender(source, s.d.Renderer)
	if err != nil {
		return ""
	}
	return string(view)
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
			d, err := template.StoredDefinition(json.RawMessage(raw), nil)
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
