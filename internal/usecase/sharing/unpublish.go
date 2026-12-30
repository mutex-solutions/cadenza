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

// Unpublished is what unpublishing an artifact did, and who still has it.
type Unpublished struct {
	// Closed and ClosedLinks identify just what Undo should switch back on.
	Closed      []SentCopy
	ClosedLinks []string
	// People are in on the artifact, Copies were sent to people, and Links still
	// let people in, to the artifact or to a copy.
	People, Copies, Links int
}

// Unpublish hides an artifact from agents and switches off public pages and
// share links. A host that may still let people in is an error, even for old
// apps that ignore the response body. A retry closes what is left.
// With keepPages, for the Undo of Republish, pages and links stay as they are.
func (s *Service) Unpublish(ctx context.Context, owner kernel.OwnerID, id string, keepPages bool) (Unpublished, error) {
	ctx, endAction := s.closingAction(ctx, owner)
	defer endAction()
	if err := s.d.Artifacts.SetPublished(ctx, owner, id, false); err != nil {
		return Unpublished{}, err
	}
	// Whoever asked may go away; their pages are closed all the same.
	ctx = context.WithoutCancel(ctx)
	out := Unpublished{Closed: []SentCopy{}}
	if !keepPages {
		closed, _, err := s.switchLinks(ctx, owner, id, nil)
		if err != nil {
			return out, err
		}
		out.ClosedLinks = closed
	}
	if err := s.unpublishCopies(ctx, owner, id, keepPages, &out); err != nil {
		return out, err
	}
	return out, s.stillReads(ctx, owner, id, &out)
}

// A link to a frozen copy has the same switch on its host as a public page.
// Copies addressed to a person have no switch and stay with that person.
func (s *Service) unpublishCopies(ctx context.Context, owner kernel.OwnerID, id string, keepPages bool, out *Unpublished) error {
	sent, err := s.d.Store.ListActiveSent(ctx, owner, id)
	if err != nil {
		return err
	}
	var open []*sharingdomain.Sent
	var cause error
	for i := range sent {
		c := &sent[i]
		if c.Audience == sharingdomain.AudiencePerson {
			out.Copies++
			continue
		}
		if c.Page.Shut(s.d.Clock.Now()) {
			continue
		}
		if keepPages {
			if c.Audience == sharingdomain.AudienceLink && !c.Unfinished() && s.knownState(c) != LinkTakenDown {
				out.Links++
			}
			continue
		}
		off, err := s.SetPage(ctx, owner, c.ID, CopySetInput{On: ptr(false)})
		switch {
		case err == nil && c.Audience == sharingdomain.AudienceLink:
			// One that is down can't be switched on now: Undo doesn't name it.
			if s.pageState(ctx, c) != LinkTakenDown {
				out.ClosedLinks = append(out.ClosedLinks, c.ID)
			}
		case err == nil:
			out.Closed = append(out.Closed, off)
		case !s.closedAnyway(ctx, c, err):
			open, cause = append(open, c), errors.Join(cause, err)
		}
	}
	if len(open) > 0 {
		return s.stillOpen(ctx, open, len(out.Closed)+len(out.ClosedLinks), cause)
	}
	return nil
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
	if !ok || first.Kind == kernel.KindInternal || kernel.DatabaseAway(cause) {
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
	if open[0].Audience == sharingdomain.AudienceLink {
		page = "its share link on "
	}
	if len(open) > 1 {
		page = "its public pages or share links on "
	}
	problem := *first
	problem.Err = cause
	problem.Msg = "Agents can't read it any more, but " + page + strings.Join(names, ", ") + " may still be open. " +
		copyFailureReason(first.Msg, names[0])
	if closed > 0 {
		problem.Msg += fmt.Sprintf(" Switched off: %d.", closed)
	}
	if problem.Fix == "" {
		problem.Fix = "Switch it off under Share"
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

// StillOff counts what Publish again did not switch back on.
type StillOff struct{ Pages, Links int }

// Republish lets agents read the artifact again, reopening only pages and
// links named by Undo. A concurrent Unpublish wins and returns a conflict.
func (s *Service) Republish(ctx context.Context, owner kernel.OwnerID, id string, open []string) (StillOff, error) {
	ctx, endAction := s.action(ctx, owner)
	defer endAction()
	if err := s.d.Artifacts.SetPublished(ctx, owner, id, true); err != nil {
		return StillOff{}, err
	}
	ctx = context.WithoutCancel(ctx)
	sent, err := s.d.Store.ListActiveSent(ctx, owner, id)
	if err != nil {
		return StillOff{}, err
	}
	asked := make(map[string]bool, len(open))
	for _, c := range open {
		asked[c] = true
	}
	_, links, err := s.switchLinks(ctx, owner, id, asked)
	if err != nil {
		return StillOff{}, err
	}
	off := StillOff{Links: links}
	var failed error
	for i := range sent {
		c := &sent[i]
		if c.Audience == sharingdomain.AudiencePerson || c.Page.OffAt.IsZero() {
			continue
		}
		if c.Audience == sharingdomain.AudienceLink && s.knownState(c) == LinkTakenDown {
			continue
		}
		if asked[c.ID] {
			if err = s.reopen(ctx, owner, c.ID); err == nil {
				continue
			}
			if errors.Is(err, errHidden) {
				return StillOff{}, err
			}
			failed = errors.Join(failed, notOnAgain(err, c.Audience))
		}
		if c.Audience == sharingdomain.AudienceLink {
			off.Links++
		} else {
			off.Pages++
		}
	}
	return off, failed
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
	if _, err = s.applyPage(ctx, was, sent, &IncomingCopySet{On: &on}); err == nil {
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
	return hiddenAgain()
}

func hiddenAgain() error {
	again := kernel.Conflict("this was unpublished again meanwhile").WithFix("publish it again if you want it back")
	again.Err = errHidden
	return again
}

func notOnAgain(cause error, audience string) error {
	first, ok := errors.AsType[*kernel.Error](cause)
	if !ok || first.Kind == kernel.KindInternal || kernel.DatabaseAway(cause) {
		return cause
	}
	problem := *first
	problem.Err = cause
	what, where := "public page", "Share → Publish"
	if audience == sharingdomain.AudienceLink {
		what, where = "share link", "Share"
	}
	problem.Msg = "Agents can read it again, but its " + what + " is still off. " + copyFailureReason(first.Msg, "its server")
	if problem.Fix == "" {
		problem.Fix = "Switch it on under " + where
	}
	return &problem
}
