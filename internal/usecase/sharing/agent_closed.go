package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// An agent never hears "published" with a link nobody can open: a page that
// an admin took down, that its source says is gone, or that the owner
// switched off or let end.

// pageCheck bounds how long an agent waits for a source to say so.
const pageCheck = 10 * time.Second

// closedPages are the copies nobody can open, by id, with why: LinkGone,
// LinkTakenDown or LinkShut.
type closedPages map[string]LinkState

// closedPages looks at the public links that could answer req. It may ask
// their source, so it runs before the transaction that uses it.
func (s *Service) closedPages(ctx context.Context, req *sharingdomain.PublishRequest) (closedPages, error) {
	if req.Dest != sharingdomain.DestHost {
		return nil, nil
	}
	sent, err := s.d.Store.ListActiveSent(ctx, req.Owner, req.ArtifactID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, pageCheck) // for all of them
	defer cancel()
	closed := closedPages{}
	for i := range sent {
		c := &sent[i]
		if !c.PublicOn(req.HostID) || c.Unfinished() {
			continue
		}
		if c.Page.Shut(s.d.Clock.Now()) {
			closed[c.ID] = LinkShut
			continue
		}
		if state := s.pageState(ctx, c); state == LinkGone || state == LinkTakenDown {
			closed[c.ID] = state
		}
	}
	return closed, nil
}

// pageState is whether an agent may be told that c's page is there. Unknown
// also stands for a source that can't be asked: the page is taken to be as it
// was last known.
func (s *Service) pageState(ctx context.Context, c *sharingdomain.Sent) LinkState {
	state := s.askPage(ctx, c)
	if state == LinkGone || state == LinkUp {
		return state
	}
	return s.knownState(c)
}

// askPage is what the source of c says of its page now, and keeps whether an
// admin took it down. A copy without a source is held here, where
// knownState knows.
func (s *Service) askPage(ctx context.Context, c *sharingdomain.Sent) LinkState {
	if s.linkDown(c.Link) {
		return LinkTakenDown
	}
	if c.HostID == "" {
		return LinkUnknown
	}
	look := s.looks.start(c.ID)
	defer look.end()
	if s.linkHere(c.Link) && c.Audience != sharingdomain.AudienceLink { // whose link says nothing of a takedown
		s.learnTakenDown(ctx, c, look, false)
	}
	// Checking what remains after a removal is an automatic lookup.
	if s.isClosing(ctx) {
		ctx = s.automatic(ctx, c.Owner)
	}
	asking, cancel := context.WithTimeout(ctx, pageCheck)
	defer cancel()
	state := s.linkState(asking, c)
	if state != LinkUp && state != LinkTakenDown {
		return state
	}
	// A later look may know better by now.
	if s.learnTakenDown(ctx, c, look, state == LinkTakenDown); c.TakenDown {
		return LinkTakenDown
	}
	return LinkUp
}

// knownState is what this server knows without asking: an admin here, or by
// the source's last answer there, took the page down.
func (s *Service) knownState(c *sharingdomain.Sent) LinkState {
	if c.TakenDown || s.linkDown(c.Link) {
		return LinkTakenDown
	}
	return LinkUnknown
}

func errTakenDown() error {
	return kernel.Conflict("an admin took this page down after a report, so nobody can open it").
		WithFix("don't share it again; tell your human, who sees it in Share")
}
