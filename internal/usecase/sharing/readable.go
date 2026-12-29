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
	out.Post.Attachments = make([]library.AttachmentView, 0, len(c.Content.Post.Attachments))
	r := pageRenderer(s.d.Renderer)
	filled := 0
	for _, a := range c.Content.Post.Attachments {
		if len(a.Data) > 0 {
			if filled++; filled > library.MaxAttachments+1 {
				continue // the one before says that there was more
			}
			a.Data = readableView(r, a, filled > library.MaxAttachments)
		}
		out.Post.Attachments = append(out.Post.Attachments, a)
	}
	return out
}

func readableView(r template.Renderer, a library.AttachmentView, tooMany bool) json.RawMessage {
	view, err := a.Data, error(nil)
	if tooMany {
		view = template.LeftOut(a.Template, r)
	} else if view, err = template.Rerender(view, r); kernel.Is(err, kernel.KindInvalid) { // too much once it is laid out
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
