package sharing

import (
	"context"
	"log/slog"
	"net/url"
	"time"

	"github.com/mutex-solutions/cadenza/internal/eventlog"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Service runs the sharing use cases: share hosts and the copies sent to
// them, copies held here (public, or for a person), consent, and agents'
// publish and send requests.
type Service struct {
	store     Store
	artifacts Artifacts
	files     Files
	remote    Remote
	render    Renderer
	mail      Mailer
	clock     kernel.Clock
	pub       Publisher
	log       *slog.Logger
	baseURL   string
	invites   InviteRules
}

// Deps are the Service's collaborators.
type Deps struct {
	Store     Store
	Artifacts Artifacts
	Files     Files
	Remote    Remote
	Renderer  Renderer
	Mailer    Mailer
	Clock     kernel.Clock
	Publisher Publisher
	Log       *slog.Logger
	// BaseURL is this server's public address: links are made from it.
	BaseURL string
	Invites InviteRules
}

// NewService returns the sharing service over its ports.
func NewService(d Deps) *Service {
	log := d.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Service{store: d.Store, artifacts: d.Artifacts, files: d.Files, remote: d.Remote, render: d.Renderer, mail: d.Mailer,
		clock: d.Clock, pub: d.Publisher, log: log, baseURL: d.BaseURL, invites: d.Invites}
}

// server is this server's host name, shown with every handle (R74).
func (s *Service) server() string {
	if u, err := url.Parse(s.baseURL); err == nil && u.Host != "" {
		return u.Host
	}
	return s.baseURL
}

// link is a copy's address: /p/ for public, /s/ for a person (ADR-0013).
func (s *Service) link(c *Copy) string {
	prefix := "/s/"
	if c.Audience == spec.AudiencePublic {
		prefix = "/p/"
	}
	return s.baseURL + prefix + c.Slug
}

// touchEvery is how often a host key's last use is written.
const touchEvery = time.Minute

// tx runs fn in a transaction and hands its events to the bus after commit.
func (s *Service) tx(ctx context.Context, fn func(r Repo, rec *recorder) error) error {
	rec := &recorder{batch: s.pub.Batch()}
	return eventlog.InTx(ctx, rec.batch, s.store.InTx, func(r Repo) error {
		rec.repo = r
		return fn(r, rec)
	})
}

// recorder appends events inside a transaction through its batch.
type recorder struct {
	repo  Repo
	batch *eventlog.Batch
}

func (rc *recorder) add(ctx context.Context, owner kernel.OwnerID, kind, artifactID, ref string, at time.Time) error {
	_, err := rc.batch.Append(ctx, rc.repo, eventlog.Event{Owner: owner, Kind: kind, ThreadID: artifactID, RefID: ref, At: at})
	return err
}
