package sharing

import (
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func checkCopyRef(f media.FileRef) error {
	if f.Block != nil && !template.CustomName(f.Block.Name) {
		return kernel.Invalid("invalid block name")
	}
	return f.Validate()
}

// confirmIncoming checks what another server sent: its filled templates have
// the bounds of those written here, and its files are stored.
func (s *Service) confirmIncoming(ctx context.Context, owner kernel.OwnerID, c CopyContent) error {
	filled := 0
	for _, a := range c.Post.Attachments {
		if a.File != nil {
			f := a.File.Stored()
			// Drawing pictures have their own checks below.
			if f.Block == nil {
				f.Drawing = nil
			}
			if err := checkCopyRef(f); err != nil {
				return err
			}
		}
		if len(a.Data) > 0 {
			if filled++; filled > library.MaxAttachments {
				return kernel.Invalid("at most %d filled templates per copy", library.MaxAttachments)
			}
			if err := template.CheckBounds(a.Data); err != nil {
				return err
			}
			if err := template.CheckViewFiles(a.Data, checkCopyRef); err != nil {
				return err
			}
		}
	}
	return s.confirmCopy(ctx, owner, c)
}

// copyFiles are the files a copy refers to: attached ones and those its
// filled templates point to.
func copyFiles(c CopyContent) []media.FileRef {
	var out []media.FileRef
	for _, a := range c.Post.Attachments {
		if a.File != nil {
			out = append(out, *a.File)
			out = append(out, a.File.Related()...)
		} else if len(a.Data) > 0 {
			for _, f := range template.ViewFiles(a.Data) {
				out = append(out, f)
				out = append(out, f.Related()...)
			}
		}
	}
	return out
}

// keepFiles makes sure the files of a copy about to be stored are still there,
// and stay: a purge may have forgotten one since they were checked. A preview
// that never arrived is no reason to refuse the copy.
func keepFiles(ctx context.Context, r Repo, c *Copy) error {
	refs := copyFiles(c.Content)
	var all []string
	for _, f := range refs {
		all = append(all, f.SHA256)
		if f.PreviewSHA256 != "" {
			all = append(all, f.PreviewSHA256)
		}
	}
	missing, err := r.KeepFiles(ctx, c.Owner, all)
	if err != nil {
		return err
	}
	for _, f := range refs {
		if slices.Contains(missing, f.SHA256) {
			return kernel.Invalid("file %q (%s) is no longer stored", f.Name, f.SHA256[:12]).
				WithFix("send it again; if that fails too, add the file to the artifact again first")
		}
	}
	return nil
}
