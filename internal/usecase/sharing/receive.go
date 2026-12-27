package sharing

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// IncomingUploadOutput is the uploads to make, from a server that keeps the
// ids of the copies it is sent.
type IncomingUploadOutput struct {
	files.UploadResponse
	KeepsIDs bool
	Can      ShareHostCan
}

// IncomingUpload signs uploads for a copy's files, to the key owner's
// storage. A sender with no files asks too, to learn that ids are kept.
func (s *Service) IncomingUpload(ctx context.Context, k *sharingdomain.HostKey, refs []media.FileRef) (IncomingUploadOutput, error) {
	if err := s.checkActive(k.Owner); err != nil {
		return IncomingUploadOutput{}, err
	}
	out := IncomingUploadOutput{UploadResponse: files.UploadResponse{Uploads: []files.Upload{}, Existing: []string{}}, KeepsIDs: true, Can: s.can()}
	if len(refs) == 0 {
		return out, nil
	}
	var err error
	refs = slices.Clone(refs)
	media.CleanStoredNames(refs)
	out.UploadResponse, err = s.d.Files.PrepareUpload(ctx, k.Owner, refs)
	return out, err
}

// Receive stores a copy another server sent with k: public at /p/, or for
// a person here (with their consent).
func (s *Service) Receive(ctx context.Context, k *sharingdomain.HostKey, in IncomingCopy) (IncomingCopyOutput, error) {
	if err := s.holds(in.Audience); err != nil {
		return IncomingCopyOutput{}, err
	}
	if err := s.checkActive(k.Owner); err != nil {
		return IncomingCopyOutput{}, err
	}
	if err := s.confirmCopy(ctx, k.Owner, in.Content); err != nil {
		return IncomingCopyOutput{}, err
	}
	var to target
	if in.Audience == sharingdomain.AudiencePerson {
		var err error
		if to, err = s.receiver(ctx, k, in); err != nil {
			return IncomingCopyOutput{}, err
		}
	}
	if in.Audience != sharingdomain.AudiencePublic {
		if _, err := s.keep(ctx, k.Owner, ""); err != nil {
			return IncomingCopyOutput{}, err
		}
	}
	c, err := s.copyFrom(k, in)
	if err != nil {
		return IncomingCopyOutput{}, err
	}
	c.Origin.ByHandle = in.byHandle()
	var state string
	var sent delivered
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if in.ID != "" {
			held, again, err := s.receiveAgain(ctx, r, k, c, in.As)
			if err != nil {
				return err
			}
			if held != nil {
				c, state = held, again
				return nil
			}
		}
		var err error
		state, sent, err = s.receiveNew(ctx, r, rec, c, to, in.As)
		return err
	})
	if err != nil {
		return IncomingCopyOutput{}, err
	}
	s.mailTo(ctx, sent)
	out, err := s.receivedAs(ctx, c, state)
	out.NoMail = c.Audience == sharingdomain.AudiencePerson && s.noMail()
	return out, err
}

// receiver is who a copy k sends is for. One asked for again is for whoever
// got it the first time, whoever has the handle now.
func (s *Service) receiver(ctx context.Context, k *sharingdomain.HostKey, in IncomingCopy) (target, error) {
	if in.ID != "" {
		_, err := s.d.Store.GetCopy(ctx, heldID(k, in.ID))
		if !kernel.Is(err, kernel.KindNotFound) {
			return target{}, err
		}
	}
	return s.findPerson(ctx, k.Owner, strings.TrimSpace(in.To))
}

// receivedAs is the answer to the server that sent c. Of a copy sent by
// handle it names the one its receiver has now.
func (s *Service) receivedAs(ctx context.Context, c *Copy, state string) (IncomingCopyOutput, error) {
	link, err := s.address(ctx, c)
	out := IncomingCopyOutput{ID: c.ID, Link: link, State: state}
	if err != nil || !c.Origin.ByHandle {
		return out, err
	}
	rcs, err := s.d.Store.ListRecipients(ctx, c.ID)
	if err != nil || len(rcs) == 0 {
		return out, err
	}
	out.To, err = s.handleFor(ctx, c.Owner, rcs[0].Person)
	return out, err
}

// handleOnce refuses a second copy of one original for a person who has one
// that was sent to a handle they had before: the sender's server can't know.
// Somebody who blocked the sender and then changed their handle is not given
// away.
func (s *Service) handleOnce(ctx context.Context, r Repo, c *Copy, to target) error {
	if !c.Origin.ByHandle || to.person.Owner == "" {
		return nil
	}
	rows, err := r.ListReceived(ctx, to.person.Owner, c.Owner)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(rows, func(o Received) bool { return o.Origin.ByHandle && c.sameOriginal(&o) })
	if at < 0 {
		return nil
	}
	old, err := r.OldHandles(ctx, to.person.Owner)
	if err != nil || !slices.ContainsFunc(old, func(o sharingdomain.OldHandle) bool { return !o.EndedAt.Before(rows[at].Recipient.CreatedAt) }) {
		return err // sent to the same handle: the sender's server may have lost the first answer
	}
	away, err := r.MovedAway(ctx, c.Owner)
	if _, moved := away[to.person.Owner]; err != nil || moved {
		return err
	}
	return kernel.Conflict("@%s already has a copy of this", to.person.Handle).
		WithFix("they may have had another @name when you sent it: update their copy in the list, or remove it and send again")
}

// holds refuses a copy for an audience this server can't show it to.
func (s *Service) holds(audience string) error {
	switch audience {
	case sharingdomain.AudiencePerson:
		return nil
	case sharingdomain.AudienceLink:
		if err := s.requireSealer(); err != nil {
			return err
		}
	}
	return s.requirePublic()
}

// copyFrom is what k sent as a copy of its owner's.
func (s *Service) copyFrom(k *sharingdomain.HostKey, in IncomingCopy) (*Copy, error) {
	now := s.d.Clock.Now()
	c, err := NewCopy(k.Owner, in.Audience, s.safe(in.Content, false), in.Origin, now)
	if err != nil {
		return nil, err
	}
	c.KeyID = k.ID
	if c.Audience != sharingdomain.AudiencePerson {
		if err := c.Page.Set(sharingdomain.PageChange{EndsAt: &in.EndsAt}, now); err != nil {
			return nil, err
		}
	}
	if err := keepID(c, k, in.ID); err != nil {
		return nil, err
	}
	if c.Audience == sharingdomain.AudienceLink {
		c.Door.OnePerson = in.OnePerson
		s.newDoor(c)
	}
	return c, nil
}

// keepID gives c the id that stands for its sender's own, if it sent one.
func keepID(c *Copy, k *sharingdomain.HostKey, id string) error {
	if id == "" {
		return nil
	}
	if !kernel.HasPrefix(id, "sc") {
		return kernel.Invalid("the copy's id is not one a server makes")
	}
	c.ID = heldID(k, id)
	return nil
}

// receiveNew stores a copy that is new here, and delivers one for a person.
func (s *Service) receiveNew(ctx context.Context, r Repo, rec *recorder, c *Copy, to target, as string) (state string, d delivered, err error) {
	if c.Audience == sharingdomain.AudiencePublic {
		if err := keepFiles(ctx, r, c); err != nil {
			return "", d, err
		}
		return sharingdomain.CopyPublic, d, r.CreateCopy(ctx, c)
	}
	if c.Audience == sharingdomain.AudienceLink {
		if err := keepFiles(ctx, r, c); err != nil {
			return "", d, err
		}
		if err := r.CreateCopy(ctx, c); err != nil {
			return "", d, err
		}
		_, err := s.goLive(ctx, r, c.Owner, as)
		return sharingdomain.CopySent, d, err
	}
	if err := r.LockOwner(ctx, c.Owner); err != nil {
		return "", d, err
	}
	if err := s.handleOnce(ctx, r, c, to); err != nil {
		return "", d, err
	}
	d, err = s.deliver(ctx, r, rec, c, to, as)
	return personState(c), d, err
}

// personState is the answer to a copy for a person: an email is answered the
// same whether or not it has an account.
func personState(sent *Copy) string {
	if sent.Origin.ByHandle {
		return sharingdomain.CopySent
	}
	return sharingdomain.CopyInvited
}

// receiveAgain answers a copy asked for a second time under one id with the
// copy held, now with what was sent this time: the sender never got the
// first answer. Nobody is told twice. as is the handle the sender's app
// showed, which has to be theirs still, as for a first send.
// held is nil when sent's id is new here.
func (s *Service) receiveAgain(ctx context.Context, r Repo, k *sharingdomain.HostKey, sent *Copy, as string) (held *Copy, state string, err error) {
	// One at a time for a sender, so a repeat finds the first.
	if err := r.LockOwner(ctx, k.Owner); err != nil {
		return nil, "", err
	}
	held, err = r.GetCopy(ctx, sent.ID)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	if held.KeyID != k.ID || held.Removed() || held.Audience != sent.Audience {
		return nil, "", kernel.NotFound("this copy was removed").WithFix("remove it from your list too, then share it again")
	}
	if err := held.Replace(sent.Content, sent.Origin, s.d.Clock.Now()); err != nil {
		return nil, "", err
	}
	if err := keepFiles(ctx, r, held); err != nil {
		return nil, "", err
	}
	if err := r.UpdateCopy(ctx, held); err != nil {
		return nil, "", err
	}
	if held.Audience == sharingdomain.AudiencePublic {
		state, err := s.pageAgain(ctx, r, held, sent.Page.EndsAt)
		return held, state, err
	}
	if _, err := s.goLive(ctx, r, k.Owner, as); err != nil {
		return nil, "", err
	}
	if s.TakenDown(held) {
		return held, sharingdomain.CopyTakenDown, nil
	}
	return held, personState(sent), nil
}

// pageAgain gives a public page asked for again the end it was asked for with.
func (s *Service) pageAgain(ctx context.Context, r Repo, held *Copy, endsAt time.Time) (state string, err error) {
	if !held.Page.EndsAt.Equal(endsAt) {
		held.Page.EndsAt = endsAt
		if err := r.SetCopyPage(ctx, held); err != nil {
			return "", err
		}
	}
	if s.TakenDown(held) {
		return sharingdomain.CopyTakenDown, nil
	}
	return sharingdomain.CopyPublic, nil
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
	if c.Audience != sharingdomain.AudiencePerson {
		if err := s.requirePublic(); err != nil {
			return IncomingCopyOutput{}, err
		}
	}
	if err := s.confirmCopy(ctx, k.Owner, in.Content); err != nil {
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
		if err := c.Replace(s.safe(in.Content, false), in.Origin, s.d.Clock.Now()); err != nil {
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
	// "sent" for an update is what every server answered before; only a copy
	// that is down says so.
	state := sharingdomain.CopySent
	if s.TakenDown(c) {
		state = sharingdomain.CopyTakenDown
	}
	return s.receivedAs(ctx, c, state)
}

// ReceiveRemove removes a copy k made: its link stops working.
func (s *Service) ReceiveRemove(ctx context.Context, k *sharingdomain.HostKey, id string) error {
	if err := s.checkActive(k.Owner); err != nil {
		return err
	}
	// A sender that got no answer asks by its own id: nothing there under it
	// is an answer too, so it can stop listing the copy.
	bySender := kernel.HasPrefix(id, "sc")
	if bySender {
		id = heldID(k, id)
	}
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockOwner(ctx, k.Owner); err != nil {
			return err
		}
		c, err := s.keyCopy(ctx, r, k, id)
		if bySender && kernel.Is(err, kernel.KindNotFound) {
			return nil
		}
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
			out = append(out, a.File.Related()...)
		} else if len(a.Data) > 0 {
			out = append(out, template.ViewFiles(a.Data)...)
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

// safe renders the summary here, from Markdown and the copy's own files:
// HTML from the server that sent the copy is never kept. A note is rendered
// line by line, and so is another artifact whose text was one (lines).
func (s *Service) safe(c CopyContent, lines bool) CopyContent {
	c.Post.Attachments = slices.Clone(c.Post.Attachments)
	for i := range c.Post.Attachments {
		a := &c.Post.Attachments[i]
		if a.File != nil {
			f := *a.File
			f.Name = media.StoredName(f.Name)
			a.File = &f
		} else {
			_, a.Data = library.StoredBlockNames(nil, a.Data)
		}
	}
	c.Post.SummaryHTML = s.summaryHTML(c, lines)
	return c
}

func (s *Service) summaryHTML(c CopyContent, lines bool) string {
	if c.Summary == "" {
		return ""
	}
	var attached []media.FileRef
	for _, a := range c.Post.Attachments {
		if a.File != nil {
			attached = append(attached, *a.File)
		}
	}
	if lines || c.Kind == librarydomain.KindCanvas {
		return library.NoteHTML(s.d.Renderer, c.Summary, attached)
	}
	return library.RenderWithFiles(s.d.Renderer, c.Summary, attached)
}

// shownHTML is the summary of a stored copy as its readers get it. A note's
// copy from before notes kept their lines is rendered again.
func (s *Service) shownHTML(c CopyContent) string {
	html, note := library.ShownHTML(c.Post.SummaryHTML)
	if !note && c.Kind == librarydomain.KindCanvas {
		html, _ = library.ShownHTML(s.summaryHTML(c, true))
	}
	return html
}

// viewable is a copy's content for the app's viewer: what it shows, without
// the Markdown it was made from. Template data from another server was
// rendered there, so it is left out; the copy's page shows it as plain text.
func (s *Service) viewable(c *Copy) CopyContent {
	out := c.Content
	out.Post.SummaryHTML = s.shownHTML(c.Content)
	out.Summary, out.Post.Summary = "", ""
	out.Post.Attachments = make([]library.AttachmentView, 0, len(c.Content.Post.Attachments))
	for _, a := range c.Content.Post.Attachments {
		if a.Data != nil {
			a.Data = shownData(c, a.Data)
		}
		out.Post.Attachments = append(out.Post.Attachments, a)
	}
	return out
}

// shownData is template data rendered on this server without its Markdown
// source, or nothing.
func shownData(c *Copy, data json.RawMessage) json.RawMessage {
	if c.KeyID != "" {
		return nil
	}
	shown, err := template.WithoutSource(data)
	if err != nil {
		return nil
	}
	return shown
}
