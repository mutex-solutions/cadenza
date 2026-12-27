package usecase

import (
	"context"
	"errors"
	"log/slog"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/links"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// SharingPorts are what the sharing context is built from.
type SharingPorts struct {
	Store    sharing.Store
	Library  *library.Service
	Files    *files.Service
	Accounts *account.Service
	Signin   *access.Signin
	Remote   sharing.Remote
	Renderer sharing.Renderer
	Mailer   sharing.Mailer
	Sealer   sharing.Sealer
	Clock    kernel.Clock
	Bus      *eventlog.Bus
	Log      *slog.Logger
}

// NewSharing builds the sharing context: share hosts, copies, people and
// consent. Links are made on the API's public address, which serves /p/
// and /s/.
func NewSharing(s Settings, p SharingPorts) *sharing.Service {
	d := sharing.Deps{Store: p.Store, Artifacts: p.Library, Files: p.Files, Remote: p.Remote,
		Renderer: p.Renderer, Mailer: p.Mailer, Sealer: p.Sealer, Accounts: p.Accounts, Clock: p.Clock, Publisher: p.Bus, Log: p.Log,
		BaseURL: s.PublicURL, Invites: sharingdomain.InviteRules{Domains: s.InviteDomains}, AllowLoopback: s.ShareHostsLoopback,
		NewcomersCanJoin: p.Signin.NewcomersCanJoin,
		HostedOff:        s.HostedOff, ReservedNames: s.ReservedNames, OffersEverybody: s.OffersEverybody}
	// The share host client also connects to sources by code and checks links.
	if c, ok := p.Remote.(sharing.Connector); ok {
		d.Connector = c
	}
	if c, ok := p.Remote.(sharing.LinkChecker); ok {
		d.LinkChecker = c
	}
	if c, ok := p.Remote.(sharing.NameReader); ok {
		d.NameReader = c
	}
	if web := s.WebURL; web != "" {
		d.WebURLFn = func() string { return web }
	}
	return sharing.NewService(d)
}

// OnDisable is what runs when an account is disabled or enabled again. Its
// browsers, phones, machines and agent sessions end for good; its content
// stays, and the apps of the people it sent copies to read them again, since
// they are hidden while it is disabled. Each part runs to the end whatever
// the request does, and an error in one doesn't skip the others.
func OnDisable(signin *access.Signin, keys *access.Service, sh *sharing.Service) func(context.Context, kernel.OwnerID) error {
	return func(ctx context.Context, id kernel.OwnerID) error {
		ctx = context.WithoutCancel(ctx)
		return errors.Join(signin.EndAll(ctx, id), keys.EndAgents(ctx, id), sh.TellReadersOf(ctx, id))
	}
}

// NewTakedowns removes reported copies for the account context's admins.
func NewTakedowns(store sharing.Store, clock kernel.Clock) *sharing.Takedowns {
	return sharing.NewTakedowns(store, clock)
}

// SharingMailer is the email the sharing context sends invites with, or
// nil when the server has none.
func SharingMailer(m account.Mailer) sharing.Mailer {
	if m == nil {
		return nil
	}
	return m
}

// LinkCopies lets pasted /p/ and /s/ links find the copies this server
// holds.
func LinkCopies(sh *sharing.Service) links.Copies { return linkCopies{sh} }

type linkCopies struct{ s *sharing.Service }

// PublicCopy is the public copy at /p/<slug>.
func (l linkCopies) PublicCopy(ctx context.Context, slug string) (links.Copy, error) {
	c, err := l.s.PublicCopy(ctx, slug)
	if err != nil {
		return links.Copy{}, err
	}
	return l.open(c)
}

// open is a copy whose page can be opened: one taken down is gone.
func (l linkCopies) open(c *sharing.Copy) (links.Copy, error) {
	if l.s.TakenDown(c) {
		return links.Copy{}, kernel.NotFound("no such page")
	}
	return links.Copy{Title: c.Content.Title}, nil
}

// SharedCopy is the copy at /s/<slug> when viewer may open it, or the
// share request waiting for viewer's answer.
func (l linkCopies) SharedCopy(ctx context.Context, slug string, viewer kernel.OwnerID) (links.Copy, error) {
	c, err := l.s.PersonCopy(ctx, viewer, slug)
	if kernel.Is(err, kernel.KindNotFound) {
		req, rerr := l.s.PersonRequest(ctx, viewer, slug)
		if rerr != nil {
			return links.Copy{}, err
		}
		return links.Copy{PendingShare: req.ID}, nil
	}
	if err != nil {
		return links.Copy{}, err
	}
	return l.open(c)
}
