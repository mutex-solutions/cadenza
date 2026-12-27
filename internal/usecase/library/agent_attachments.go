package library

// The checks on a post's attachments: filled templates, pages and files.

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// checkAttachments checks every attachment and collects its files, before
// any transaction opens.
func (s *Service) checkAttachments(ctx context.Context, a Actor, in []AttachmentInput) (checked, error) {
	c := checked{atts: make([]Attachment, len(in))}
	for i, at := range in {
		switch {
		case at.Template != "" && at.File != nil:
			return c, kernel.Invalid("attachment %d has both a template and a file", i+1).WithFix("send one or the other")
		case at.Template != "":
			if err := s.checkTemplate(ctx, a, i, at, &c); err != nil {
				return c, err
			}
		case at.File != nil:
			f := at.File.Stored()
			if f.Block != nil {
				return c, kernel.Invalid("send a file or fill the block by name")
			}
			if err := f.Validate(); err != nil {
				return c, err
			}
			c.atts[i] = Attachment{Index: i, File: &f}
			c.addFile(f)
		default:
			return c, kernel.Invalid("attachment %d is empty", i+1).WithFix("give it a template or a file")
		}
	}
	return c, nil
}

// checkTemplate checks attachment i, a filled template, into c.
func (s *Service) checkTemplate(ctx context.Context, a Actor, i int, at AttachmentInput, c *checked) error {
	tc, err := s.templates.Check(ctx, a.Owner, at.Template, at.Version, at.Data)
	if err != nil {
		return err
	}
	if tc.Pages && c.pages {
		// A link, a pin and an address name a page or part of the post, not of one attachment.
		return kernel.Invalid("a post takes one set of pages").WithFix("put all pages into one $pages list, or post a second artifact")
	}
	c.pages = c.pages || tc.Pages
	data, err := template.StoredData(tc.View, at.Data)
	if err != nil {
		return err
	}
	c.atts[i] = Attachment{Index: i, Template: at.Template, Version: tc.Version, Data: data, View: tc.View}
	for _, f := range tc.Files {
		if page, ok := tc.HTML[f.SHA256]; ok && f.Block != nil {
			if len(c.generated) >= 20 {
				return kernel.Invalid("use at most 20 blocks")
			}
			c.generated = append(c.generated, generatedBlock{f, page})
			for _, pic := range f.Related() {
				c.addFile(pic)
			}
			continue
		}
		c.addFile(f)
	}
	c.review = c.review || tc.Review
	if tc.Question == nil {
		return nil
	}
	if c.question != nil {
		return kernel.Invalid("a post can ask only one question").WithFix("use one options attachment per post")
	}
	c.question = tc.Question
	return nil
}

// addFile adds a file and its preview, if it has one.
func (c *checked) addFile(f media.FileRef) {
	c.refs = append(c.refs, f)
	for _, r := range f.Related() {
		c.addFile(r)
	}
	if f.PreviewSHA256 != "" {
		c.refs = append(c.refs, previewRef(f))
	}
}

func hashes(refs []media.FileRef) []string {
	out := make([]string, 0, len(refs))
	for _, r := range refs {
		out = append(out, r.SHA256)
	}
	return out
}
