package sharing

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// IncomingUpload signs uploads for a copy's files, to the key owner's storage.
func (s *Service) IncomingUpload(ctx context.Context, k *sharingdomain.HostKey, refs []media.FileRef) (files.UploadResponse, error) {
	if err := s.checkActive(k.Owner); err != nil {
		return files.UploadResponse{}, err
	}
	return s.d.Files.PrepareUpload(ctx, k.Owner, refs)
}

// Receive stores a copy another server sent with k: public at /p/, or for
// a person here (with their consent).
func (s *Service) Receive(ctx context.Context, k *sharingdomain.HostKey, in IncomingCopy) (IncomingCopyOutput, error) {
	if in.Audience == sharingdomain.AudiencePublic {
		if err := s.requirePublic(); err != nil {
			return IncomingCopyOutput{}, err
		}
	}
	if err := s.checkActive(k.Owner); err != nil {
		return IncomingCopyOutput{}, err
	}
	if err := s.d.Files.Confirm(ctx, k.Owner, copyFiles(in.Content)); err != nil {
		return IncomingCopyOutput{}, err
	}
	var to target
	if in.Audience == sharingdomain.AudiencePerson {
		var err error
		if to, err = s.findPerson(ctx, strings.TrimSpace(in.To)); err != nil {
			return IncomingCopyOutput{}, err
		}
	}
	now := s.d.Clock.Now()
	c, err := NewCopy(k.Owner, in.Audience, s.safe(in.Content), in.Origin, now)
	if err != nil {
		return IncomingCopyOutput{}, err
	}
	c.KeyID, c.SentBy = k.ID, in.SentBy
	state := sharingdomain.CopyPublic
	var mail *account.Mail
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if c.Audience == sharingdomain.AudiencePublic {
			if err := keepFiles(ctx, r, c); err != nil {
				return err
			}
			return r.CreateCopy(ctx, c)
		}
		d, err := s.deliver(ctx, r, rec, c, to)
		state, mail = sharingdomain.CopySent, d.mail
		if mail != nil {
			state = sharingdomain.CopyInvited
		}
		return err
	})
	if err != nil {
		return IncomingCopyOutput{}, err
	}
	s.sendMail(ctx, mail)
	return IncomingCopyOutput{ID: c.ID, Link: s.link(ctx, c), State: state}, nil
}

// ReceiveUpdate replaces a copy k made with a newer version.
func (s *Service) ReceiveUpdate(ctx context.Context, k *sharingdomain.HostKey, id string, in IncomingCopy) (IncomingCopyOutput, error) {
	if err := s.checkActive(k.Owner); err != nil {
		return IncomingCopyOutput{}, err
	}
	c, err := s.keyCopy(ctx, s.d.Store, k, id)
	if err != nil {
		return IncomingCopyOutput{}, err
	}
	if c.Audience == sharingdomain.AudiencePublic {
		if err := s.requirePublic(); err != nil {
			return IncomingCopyOutput{}, err
		}
	}
	if err := s.d.Files.Confirm(ctx, k.Owner, copyFiles(in.Content)); err != nil {
		return IncomingCopyOutput{}, err
	}
	err = s.tx(ctx, func(r Repo, _ *recorder) error {
		if err := r.LockOwner(ctx, k.Owner); err != nil {
			return err
		}
		// Read again: it may have been taken back while its files were checked.
		if c, err = s.keyCopy(ctx, r, k, id); err != nil {
			return err
		}
		if err := c.Replace(s.safe(in.Content), in.Origin, s.d.Clock.Now()); err != nil {
			return err
		}
		if err := keepFiles(ctx, r, c); err != nil {
			return err
		}
		return r.UpdateCopy(ctx, c)
	})
	if err != nil {
		return IncomingCopyOutput{}, err
	}
	return IncomingCopyOutput{ID: c.ID, Link: s.link(ctx, c), State: sharingdomain.CopySent}, nil
}

// ReceiveRemove removes a copy k made: its link stops working.
func (s *Service) ReceiveRemove(ctx context.Context, k *sharingdomain.HostKey, id string) error {
	if err := s.checkActive(k.Owner); err != nil {
		return err
	}
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockOwner(ctx, k.Owner); err != nil {
			return err
		}
		c, err := s.keyCopy(ctx, r, k, id)
		if err != nil {
			return err
		}
		return s.takeBack(ctx, r, rec, c, s.d.Clock.Now())
	})
}

// keyCopy is a copy k made; any other is "not found", so one key can't
// touch another's copies.
func (s *Service) keyCopy(ctx context.Context, r Repo, k *sharingdomain.HostKey, id string) (*Copy, error) {
	c, err := r.GetCopy(ctx, id)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return nil, err
	}
	if err != nil || c.KeyID != k.ID || c.Removed() {
		return nil, kernel.NotFound("copy %s not found", id)
	}
	return c, nil
}

// copyFiles are the files a copy refers to: attached ones and those its
// filled templates point to.
func copyFiles(c CopyContent) []media.FileRef {
	var out []media.FileRef
	for _, a := range c.Post.Attachments {
		if a.File != nil {
			out = append(out, *a.File)
		} else if len(a.Data) > 0 {
			out = append(out, template.ViewFiles(a.Data)...)
		}
	}
	return out
}

// hashesOf are the files' hashes, previews included.
func hashesOf(refs []media.FileRef) []string {
	var all []string
	for _, f := range refs {
		all = append(all, f.SHA256)
		if f.PreviewSHA256 != "" {
			all = append(all, f.PreviewSHA256)
		}
	}
	return all
}

// keepFiles makes sure the files of a copy about to be stored are still there,
// and stay: a purge may have forgotten one since they were checked. A preview
// that never arrived is no reason to refuse the copy.
func keepFiles(ctx context.Context, r Repo, c *Copy) error {
	refs := copyFiles(c.Content)
	missing, err := r.KeepFiles(ctx, c.Owner, hashesOf(refs))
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

// safe renders the summary here, from Markdown and the copy's own files:
// HTML from the server that sent the copy is never kept.
func (s *Service) safe(c CopyContent) CopyContent {
	c.Post.SummaryHTML = ""
	if c.Summary != "" {
		var attached []media.FileRef
		for _, a := range c.Post.Attachments {
			if a.File != nil {
				attached = append(attached, *a.File)
			}
		}
		c.Post.SummaryHTML = library.RenderWithFiles(s.d.Renderer, c.Summary, attached)
	}
	return c
}

// viewable is a copy's content for the app's viewer. Template data from
// another server was rendered there, so it is left out; the copy's page
// shows it as plain text.
func viewable(c *Copy) CopyContent {
	out := c.Content
	if c.KeyID == "" {
		return out
	}
	out.Post.Attachments = make([]library.AttachmentView, 0, len(c.Content.Post.Attachments))
	for _, a := range c.Content.Post.Attachments {
		if a.Data != nil {
			a.Data = json.RawMessage(nil)
		}
		out.Post.Attachments = append(out.Post.Attachments, a)
	}
	return out
}
