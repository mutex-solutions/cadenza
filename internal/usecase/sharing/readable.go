package sharing

import (
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Readable is a copy's content for its page at /p/ or /s/: the summary as
// rendered here on arrival and each template attachment's data
// with its markdown rendered again here, so no HTML from another server
// reaches the page. Data that isn't a readable View is left out. The
// Markdown source stays here: the page is given only what it shows. What is
// larger than anything written here gives way to a sentence that says so.
func (s *Service) Readable(c *Copy) CopyContent {
	out := c.Content
	out.Post.SummaryHTML = s.shownHTML(c.Content)
	out.Summary, out.Post.Summary = "", ""
	kept, cut := library.WithinLimit(c.Content.Post.Attachments)
	out.Post.Attachments = make([]library.AttachmentView, 0, len(kept)+1)
	r := pageRenderer(s.d.Renderer)
	for _, a := range kept {
		a.Template = template.CleanViewName(a.Template)
		if len(a.Data) > 0 {
			a.Data = readableView(r, a)
		}
		out.Post.Attachments = append(out.Post.Attachments, a)
	}
	if cut {
		out.Post.Attachments = append(out.Post.Attachments, library.AttachmentView{Index: len(kept), Template: "left_out", Data: shownLeftOut(r)})
	}
	return out
}

// shownLeftOut stands in place of the attachments over their number.
func shownLeftOut(r template.Renderer) json.RawMessage {
	view, err := template.WithoutSource(template.LeftOut("left_out", r))
	if err != nil {
		return nil
	}
	return view
}

func readableView(r template.Renderer, a library.AttachmentView) json.RawMessage {
	view, err := template.Rerender(a.Data, r)
	if kernel.Is(err, kernel.KindInvalid) { // too much once it is laid out
		view, err = template.LeftOut(a.Template, r), nil
	}
	if err == nil {
		view, err = template.WithoutSource(view)
	}
	if err != nil {
		return nil
	}
	return view
}

// Repeated short items on one page share their HTML. Rerender still counts
// every occurrence toward the size of its view. Typed notes keep their own
// line handling.
func pageRenderer(r template.Renderer) template.Renderer {
	cached := &pageText{render: r, short: make(map[string]string)}
	type notes interface {
		RenderNote(string, map[string]string) string
	}
	if n, ok := r.(notes); ok {
		return struct {
			*pageText
			notes
		}{cached, n}
	}
	return cached
}

type pageText struct {
	render template.Renderer
	short  map[string]string
}

func (p *pageText) Render(md string) string {
	if html, ok := p.short[md]; ok {
		return html
	}
	html := p.render.Render(md)
	if len(p.short) < 256 && len(md)+len(html) <= 512 {
		p.short[md] = html
	}
	return html
}
