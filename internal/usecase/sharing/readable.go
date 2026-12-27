package sharing

import (
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Readable is a copy's content for its page at /p/ or /s/: the summary as
// rendered here on arrival and each template attachment's data
// with its markdown rendered again here, so no HTML from another server
// reaches the page. Data that isn't a readable View is left out. The
// Markdown source stays here: the page is given only what it shows.
func (s *Service) Readable(c *Copy) CopyContent {
	out := c.Content
	out.Post.SummaryHTML = s.shownHTML(c.Content)
	out.Summary, out.Post.Summary = "", ""
	out.Post.Attachments = make([]library.AttachmentView, 0, len(c.Content.Post.Attachments))
	for _, a := range c.Content.Post.Attachments {
		if len(a.Data) > 0 {
			view, err := template.Rerender(a.Data, s.d.Renderer)
			if err == nil {
				view, err = template.WithoutSource(view)
			}
			if err != nil {
				view = json.RawMessage(nil)
			}
			a.Data = view
		}
		out.Post.Attachments = append(out.Post.Attachments, a)
	}
	return out
}
