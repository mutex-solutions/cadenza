package sharing

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Whoever unpublishes an artifact means that nobody else reads it any more: its
// public pages are switched off with it. They keep their links, so Undo can
// switch on the very same ones. Copies sent to people, and the people it is
// shared with, stay.

// Unpublished is what unpublishing an artifact did, and who still has it.
type Unpublished struct {
	// Closed are the public pages it switched off.
	Closed []SentCopy
	// People are in on the artifact, Copies were sent to people, and Links still
	// let people in, to the artifact or to a copy.
	People, Copies, Links int
}

// Unpublish takes one of the owner's own artifacts back from their agents and
// switches off its public pages that are on. A page that may still be open is an
// error, also for apps that read nothing else of the answer: nobody is told
// that all is closed while it isn't. Asked again it goes on with what is left.
// With keepPages, for the Undo of Republish, the pages stay as they are.
func (s *Service) Unpublish(ctx context.Context, owner kernel.OwnerID, id string, keepPages bool) (Unpublished, error) {
	if err := s.d.Artifacts.SetPublished(ctx, owner, id, false); err != nil {
		return Unpublished{}, err
	}
	// Whoever asked may go away; their pages are closed all the same.
	ctx = context.WithoutCancel(ctx)
	sent, err := s.d.Store.ListActiveSent(ctx, owner, id)
	if err != nil {
		return Unpublished{}, err
	}
	out := Unpublished{Closed: []SentCopy{}}
	var open []*sharingdomain.Sent
	var cause error
	for i := range sent {
		c := &sent[i]
		if c.Audience == sharingdomain.AudienceLink && !c.Unfinished() && !c.TakenDown && !c.Page.Shut(s.d.Clock.Now()) {
			out.Links++ // whoever has it can still take the copy
			continue
		}
		if c.Audience != sharingdomain.AudiencePublic {
			out.Copies++
			continue
		}
		if keepPages || c.Page.Shut(s.d.Clock.Now()) {
			continue
		}
		off, err := s.SetPage(ctx, owner, c.ID, CopySetInput{On: ptr(false)})
		switch {
		case err == nil:
			out.Closed = append(out.Closed, off)
		case !s.closedAnyway(ctx, c, err):
			open, cause = append(open, c), errors.Join(cause, err)
		}
	}
	if len(open) > 0 {
		return out, s.stillOpen(ctx, open, len(out.Closed), cause)
	}
	return out, s.stillReads(ctx, owner, id, &out)
}

// closedAnyway reports whether nobody can open the page though switching it off
// failed: it was removed meanwhile, or its source, which no longer knows this
// server, says so.
func (s *Service) closedAnyway(ctx context.Context, c *sharingdomain.Sent, err error) bool {
	now, gerr := s.d.Store.GetSent(ctx, c.Owner, c.ID)
	if kernel.Is(gerr, kernel.KindNotFound) || gerr == nil && now.Removed() {
		return true
	}
	if gerr != nil || now.Unfinished() || kernel.Is(err, kernel.KindUnavailable) {
		return false
	}
	state := s.askPage(ctx, now)
	return state == LinkGone || state == LinkShut
}

// stillOpen says which public pages may still be open.
func (s *Service) stillOpen(ctx context.Context, open []*sharingdomain.Sent, closed int, cause error) error {
	first, ok := errors.AsType[*kernel.Error](cause)
	if !ok || first.Kind == kernel.KindInternal {
		return cause
	}
	places := s.deleteCopySources(ctx, open[0].Owner)
	names := make([]string, 0, len(open))
	for _, c := range open[:min(len(open), maxNamedRemovals)] {
		names = append(names, nameOfCopySource(c, places))
	}
	if more := len(open) - maxNamedRemovals; more > 0 {
		names = append(names, fmt.Sprintf("%d more", more))
	}
	page := "its public page on "
	if len(open) > 1 {
		page = "its public pages on "
	}
	problem := *first
	problem.Err = cause
	problem.Msg = "Agents can't read it any more, but " + page + strings.Join(names, ", ") + " may still be open. " +
		copyFailureReason(first.Msg, names[0])
	if closed > 0 {
		problem.Msg += fmt.Sprintf(" Switched off: %d.", closed)
	}
	if problem.Fix == "" {
		problem.Fix = "Switch it off under Share → Publish"
	}
	return &problem
}

// stillReads counts who keeps reading an unpublished artifact.
func (s *Service) stillReads(ctx context.Context, owner kernel.OwnerID, id string, out *Unpublished) error {
	people, err := s.d.Store.ListSharePeople(ctx, owner, id)
	if err != nil {
		return err
	}
	for i := range people {
		if people[i].State == librarydomain.ShareIn && !people[i].Closed {
			out.People++
		}
	}
	links, err := s.d.Store.ListShareLinks(ctx, owner, id)
	if err != nil {
		return err
	}
	for i := range links {
		if links[i].State(s.d.Clock.Now()) == sharingdomain.ShareLinkOpen && !s.isDown(shareLinkPath+links[i].ID) {
			out.Links++
		}
	}
	return nil
}

// Republish lets agents read an unpublished artifact again. Of its public pages
// it switches on only open, those an Undo names, and returns how many are still
// switched off: a page never opens again unasked. When the owner unpublishes it
// once more meanwhile, that counts: the pages stay closed and it is a conflict.
func (s *Service) Republish(ctx context.Context, owner kernel.OwnerID, id string, open []string) (int, error) {
	if err := s.d.Artifacts.SetPublished(ctx, owner, id, true); err != nil {
		return 0, err
	}
	ctx = context.WithoutCancel(ctx)
	sent, err := s.d.Store.ListActiveSent(ctx, owner, id)
	if err != nil {
		return 0, err
	}
	asked := make(map[string]bool, len(open))
	for _, c := range open {
		asked[c] = true
	}
	off := 0
	var failed error
	for i := range sent {
		c := &sent[i]
		if c.Audience != sharingdomain.AudiencePublic || c.Page.OffAt.IsZero() {
			continue
		}
		if asked[c.ID] {
			if err = s.reopen(ctx, owner, c.ID); err == nil {
				continue
			}
			if errors.Is(err, errHidden) {
				return 0, err
			}
			failed = errors.Join(failed, err)
		}
		off++
	}
	return off, notOnAgain(failed)
}

// errHidden marks that the artifact was unpublished while its page was opened.
var errHidden = errors.New("unpublished meanwhile")

// reopen switches a public page on for Undo. The page counts as on, under the
// artifact's lock, before its source is asked: an Unpublish after that finds it
// and one before it is seen here. Is the source not done yet when Unpublish
// asks for the page, then Unpublish says that it may still be open, and it is
// switched off here.
func (s *Service) reopen(ctx context.Context, owner kernel.OwnerID, id string) error {
	if err := s.openAgain(ctx, owner, id); err != nil {
		return err
	}
	err := s.tx(ctx, func(r Repo, _ *recorder) error { return stillPublished(ctx, r, owner, id) })
	if errors.Is(err, errHidden) {
		if _, off := s.SetPage(ctx, owner, id, CopySetInput{On: ptr(false)}); off != nil {
			return errors.Join(err, off)
		}
	}
	return err
}

func (s *Service) openAgain(ctx context.Context, owner kernel.OwnerID, id string) error {
	claim := "page " + id
	if !s.claim(claim) {
		return kernel.Conflict("this page is being changed right now").WithFix("wait a moment, then try again")
	}
	defer s.unclaim(claim)
	sent, err := s.page(ctx, owner, id)
	if err != nil {
		return err
	}
	was, on := *sent, true
	if err := sent.Page.Set(sharingdomain.PageChange{On: &on}, s.d.Clock.Now()); err != nil {
		return err
	}
	err = s.tx(ctx, func(r Repo, _ *recorder) error {
		if err := stillPublished(ctx, r, owner, id); err != nil {
			return err
		}
		return r.SetSentPage(ctx, sent)
	})
	if err != nil {
		return err
	}
	if _, err = s.applyPage(ctx, sent, &IncomingCopySet{On: &on}, sent.Name); err == nil {
		return nil
	}
	if undo := s.d.Store.SetSentPage(ctx, &was); undo != nil && !kernel.Is(undo, kernel.KindNotFound) {
		err = errors.Join(err, undo)
	}
	return err
}

// stillPublished holds the artifact of the sent copy id; an error marked
// errHidden once it is unpublished.
func stillPublished(ctx context.Context, r Repo, owner kernel.OwnerID, id string) error {
	sent, err := r.GetSent(ctx, owner, id)
	if err != nil {
		return err
	}
	published, err := r.HoldPublished(ctx, owner, sent.ArtifactID)
	if err != nil || published {
		return err
	}
	again := kernel.Conflict("this was unpublished again meanwhile").WithFix("publish it again if you want it back")
	again.Err = errHidden
	return again
}

func notOnAgain(cause error) error {
	first, ok := errors.AsType[*kernel.Error](cause)
	if !ok || first.Kind == kernel.KindInternal {
		return cause
	}
	problem := *first
	problem.Err = cause
	problem.Msg = "Agents can read it again, but its public page is still off. " + copyFailureReason(first.Msg, "its server")
	if problem.Fix == "" {
		problem.Fix = "Switch it on under Share → Publish"
	}
	return &problem
}
