package sharing

import (
	"context"
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// This file is the host's side: keys for other servers, copies they send,
// and what the public pages read.

// HostKeys lists the keys other servers publish with.
func (s *Service) HostKeys(ctx context.Context, owner kernel.OwnerID) (spec.HostKeyList, error) {
	keys, err := s.store.ListHostKeys(ctx, owner)
	if err != nil {
		return spec.HostKeyList{}, err
	}
	out := spec.HostKeyList{Keys: make([]spec.HostKey, 0, len(keys))}
	for _, k := range keys {
		w := spec.HostKey{ID: k.ID, Label: k.Label, CreatedAt: kernel.Millis(k.CreatedAt)}
		if !k.LastUsedAt.IsZero() {
			w.LastUsedAt = kernel.Millis(k.LastUsedAt)
		}
		out.Keys = append(out.Keys, w)
	}
	return out, nil
}

// AddHostKey makes a key for another server; the secret is shown once.
func (s *Service) AddHostKey(ctx context.Context, owner kernel.OwnerID, label string) (spec.HostKeyOutput, error) {
	k, secret, err := NewHostKey(owner, label, s.clock.Now())
	if err != nil {
		return spec.HostKeyOutput{}, err
	}
	if err := s.store.CreateHostKey(ctx, k); err != nil {
		return spec.HostKeyOutput{}, err
	}
	return spec.HostKeyOutput{ID: k.ID, Key: secret}, nil
}

// RemoveHostKey stops a key. The copies it made stay.
func (s *Service) RemoveHostKey(ctx context.Context, owner kernel.OwnerID, id string) error {
	return s.store.DeleteHostKey(ctx, owner, id)
}

// AuthenticateHostKey finds the key a server presents.
func (s *Service) AuthenticateHostKey(ctx context.Context, secret string) (*HostKey, error) {
	k, err := s.store.HostKeyByHash(ctx, kernel.HashSecret(secret))
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.Unauthorized("this host key is not valid here").WithFix("make a new host key on this server and add it again")
	}
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	if now.Sub(k.LastUsedAt) >= touchEvery {
		if err := s.store.TouchHostKey(ctx, k.ID, now); err != nil {
			return nil, err
		}
	}
	return k, nil
}

// IncomingUpload signs uploads for a copy's files, to the key owner's storage.
func (s *Service) IncomingUpload(ctx context.Context, k *HostKey, refs []media.FileRef) (spec.UploadResponse, error) {
	return s.files.PrepareUpload(ctx, k.Owner, refs)
}

// Receive stores a copy another server sent with k: public at /p/, or for
// a person here (with their consent).
func (s *Service) Receive(ctx context.Context, k *HostKey, in spec.IncomingCopy) (spec.IncomingCopyOutput, error) {
	if err := s.files.Confirm(ctx, k.Owner, files(in.Content)); err != nil {
		return spec.IncomingCopyOutput{}, err
	}
	now := s.clock.Now()
	c, err := NewCopy(k.Owner, in.Audience, s.safe(in.Content), in.Origin, now)
	if err != nil {
		return spec.IncomingCopyOutput{}, err
	}
	c.KeyID, c.SentBy = k.ID, in.SentBy
	state := spec.CopyPublic
	var mail *Mail
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if c.Audience == spec.AudiencePublic {
			return r.CreateCopy(ctx, c)
		}
		d, err := s.deliver(ctx, r, rec, c, in.To)
		state, mail = spec.CopySent, d.mail
		if mail != nil {
			state = spec.CopyInvited
		}
		return err
	})
	if err != nil {
		return spec.IncomingCopyOutput{}, err
	}
	s.sendMail(ctx, mail)
	return spec.IncomingCopyOutput{ID: c.ID, Link: s.link(c), State: state}, nil
}

// ReceiveUpdate replaces a copy k made with a newer version.
func (s *Service) ReceiveUpdate(ctx context.Context, k *HostKey, id string, in spec.IncomingCopy) (spec.IncomingCopyOutput, error) {
	if err := s.files.Confirm(ctx, k.Owner, files(in.Content)); err != nil {
		return spec.IncomingCopyOutput{}, err
	}
	c, err := s.keyCopy(ctx, k, id)
	if err != nil {
		return spec.IncomingCopyOutput{}, err
	}
	if err := c.Replace(s.safe(in.Content), in.Origin, s.clock.Now()); err != nil {
		return spec.IncomingCopyOutput{}, err
	}
	if err := s.store.UpdateCopy(ctx, c); err != nil {
		return spec.IncomingCopyOutput{}, err
	}
	return spec.IncomingCopyOutput{ID: c.ID, Link: s.link(c), State: spec.CopySent}, nil
}

// ReceiveRemove removes a copy k made: its link stops working.
func (s *Service) ReceiveRemove(ctx context.Context, k *HostKey, id string) error {
	c, err := s.keyCopy(ctx, k, id)
	if err != nil {
		return err
	}
	c.Remove(s.clock.Now())
	return s.store.UpdateCopy(ctx, c)
}

// keyCopy is a copy k made; any other is "not found" (threat model T11).
func (s *Service) keyCopy(ctx context.Context, k *HostKey, id string) (*Copy, error) {
	c, err := s.store.GetCopy(ctx, id)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return nil, err
	}
	if err != nil || c.KeyID != k.ID || c.Removed() {
		return nil, kernel.NotFound("copy %s not found", id)
	}
	return c, nil
}

// files are the files a copy refers to.
func files(c spec.CopyContent) []media.FileRef {
	var out []media.FileRef
	for _, a := range c.Post.Attachments {
		if a.File != nil {
			out = append(out, *a.File)
		}
	}
	return out
}

// safe renders the summary here, from Markdown: HTML from the server that
// sent the copy is never kept.
func (s *Service) safe(c spec.CopyContent) spec.CopyContent {
	c.Post.SummaryHTML = ""
	if c.Summary != "" {
		c.Post.SummaryHTML = s.render.Render(c.Summary)
	}
	return c
}

// viewable is a copy's content for the app's viewer. Template data from
// another server was rendered there, so it is left out; the copy's page
// shows it as plain text.
func viewable(c *Copy) spec.CopyContent {
	out := c.Content
	if c.KeyID == "" {
		return out
	}
	out.Post.Attachments = make([]spec.AttachmentView, 0, len(c.Content.Post.Attachments))
	for _, a := range c.Content.Post.Attachments {
		if a.Data != nil {
			a.Data = json.RawMessage(nil)
		}
		out.Post.Attachments = append(out.Post.Attachments, a)
	}
	return out
}

// PublicCopy is the copy at /p/<slug>: public and not removed.
func (s *Service) PublicCopy(ctx context.Context, slug string) (*Copy, error) {
	c, err := s.bySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if c.Audience != spec.AudiencePublic {
		return nil, kernel.NotFound("no such page")
	}
	return c, nil
}

// PersonCopy is the copy at /s/<slug> for a signed-in viewer: its
// recipient, once accepted, or its sender (R38: the server checks who opens it).
func (s *Service) PersonCopy(ctx context.Context, viewer kernel.OwnerID, slug string) (*Copy, error) {
	c, err := s.bySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if c.Audience != spec.AudiencePerson {
		return nil, kernel.NotFound("no such page")
	}
	if c.Owner == viewer {
		return c, nil
	}
	_, err = s.SharedCopy(ctx, viewer, c.ID)
	if kernel.Is(err, kernel.KindNotFound) || kernel.Is(err, kernel.KindForbidden) {
		return nil, kernel.NotFound("no such page")
	}
	return c, err
}

// CopyFile signs a link to one of a copy's files, for its page.
func (s *Service) CopyFile(ctx context.Context, c *Copy, sha256 string) (spec.FileURL, error) {
	return s.copyFile(ctx, c, sha256)
}

func (s *Service) bySlug(ctx context.Context, slug string) (*Copy, error) {
	if slug == "" || len(slug) > kernel.MaxIDBytes {
		return nil, kernel.NotFound("no such page")
	}
	c, err := s.store.GetCopyBySlug(ctx, slug)
	if kernel.Is(err, kernel.KindNotFound) || err == nil && c.Removed() {
		return nil, kernel.NotFound("no such page")
	}
	return c, err
}
