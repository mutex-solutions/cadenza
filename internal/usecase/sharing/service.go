package sharing

import (
	"context"
	"log/slog"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/linkbase"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// Service runs the sharing use cases: share hosts and the copies sent to
// them, copies held here (public, or for a person), consent, and agents'
// publish and send requests.
type Service struct {
	d   Deps
	log *slog.Logger
	// claims keeps one allow's side effect running per request in this
	// process; a publishing row without an active claim is a crashed attempt
	// that a retry resumes.
	claimsMu sync.Mutex
	claims   map[string]bool
	// moves are kept only while an account has something under way.
	moves map[kernel.OwnerID]*hostMoves
	// linking counts the public links agents of one computer are making now.
	linking   map[string]int
	connOnce  sync.Once
	connState *connections
	// down tells whether a link on this server was taken down; nil when
	// nothing here can be.
	down func(link string) bool
	// refused are the sources that disconnected this server.
	refused *refusals
	// Closing and automatic checks each have their own minute and places.
	asking, checks, closing asking
	// looks orders what sources say of the copies they hold.
	looks *looks
	// turns shares the automatic updates out between accounts and hosts.
	turns *syncTurns
	// reserved are the handles nobody can choose here.
	reserved sharingdomain.Reserved
	// notFree and nobody count handles tried that aren't free, and sends to
	// handles nobody has: many are a search for who is here.
	notFree, nobody *accountWindow
	// agentNobody is nobody for what an owner's own agents write.
	agentNobody *accountWindow
	// mentionAfter is the owner whose mention was looked up last.
	mentionAfter atomic.Pointer[kernel.OwnerID]
	// toldAgain counts tellings of an address used for the same page before.
	toldAgain *accountWindow
	// mails are the emails going out behind an answer.
	mails sync.WaitGroup
	// mailing keeps those to one address in their order and tries them again
	// until trying ends (FinishMail); unsent counts those given up for that.
	mailing  account.MailLine
	trying   context.Context
	endTries context.CancelFunc
	unsent   atomic.Int64
}

// Deps are the Service's collaborators.
type Deps struct {
	Store     Store
	Artifacts Artifacts
	Files     Files
	Remote    Remote
	Renderer  Renderer
	// Mailer sends invite emails; nil when the server has no email.
	Mailer Mailer
	// Sealer hides the links of copies in the database; without one this
	// server holds no copies by link.
	Sealer Sealer
	// Accounts files reports and keeps the "stop all invites" list.
	Accounts  Accounts
	Clock     kernel.Clock
	Publisher Publisher
	Log       *slog.Logger
	// BaseURL is this server's public address: links are made from it.
	BaseURL string
	Invites sharingdomain.InviteRules
	// AllowLoopback lets a share host be on this computer with plain http,
	// for tests and trials; never in production.
	AllowLoopback bool
	// HostedOff refuses Cadenza Hosted as a share host: no connecting,
	// publishing, sending or syncing there.
	HostedOff bool
	// Connector talks to another server while connecting to it by code; nil
	// in tests that don't connect.
	Connector Connector
	// LinkChecker checks the link of a copy its source won't remove; without
	// one, no such copy counts as gone.
	LinkChecker LinkChecker
	// WebURL is where this server's web app is, for confirm links; BaseURL
	// when unset.
	WebURLFn func() string
	// NameReader asks a source how the owner appears there; nil when none
	// can be asked.
	NameReader NameReader
	// ReservedNames are handles nobody can choose here, on top of our own.
	ReservedNames []string
	// NewcomersCanJoin reports whether somebody with no account gets one here
	// by signing in; nil where nobody does. Emails promise no more than that.
	NewcomersCanJoin func(context.Context) (bool, error)
	// OffersEverybody lets the people field offer everyone with a live
	// handle; otherwise only people its owner knows.
	OffersEverybody bool
}

// WebURL is this server's web app address.
func (d Deps) WebURL() string {
	if d.WebURLFn != nil {
		return d.WebURLFn()
	}
	return d.BaseURL
}

// NewService returns the sharing service over its ports.
func NewService(d Deps) *Service {
	log := d.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	s := &Service{d: d, log: log, claims: map[string]bool{}, linking: map[string]int{}, moves: map[kernel.OwnerID]*hostMoves{}, refused: newRefusals(), looks: newLooks(), turns: newSyncTurns(d.Clock),
		closing:  newAsking(d.Clock, 120, asksAtOnce),
		asking:   newAsking(d.Clock, HostAsksPerMinute, asksAtOnce),
		checks:   newAsking(d.Clock, 30, 2),
		reserved: sharingdomain.NewReserved(d.ReservedNames), notFree: newHourly(d.Clock, sharingdomain.NotFreePerHour),
		nobody: newHourly(d.Clock, sharingdomain.NobodyPerHour), agentNobody: newHourly(d.Clock, sharingdomain.AgentNobodyPerHour), toldAgain: newHourly(d.Clock, 0)}
	s.trying, s.endTries = context.WithCancel(context.Background())
	s.wrapSources()
	return s
}

// server is this server's host name, shown with every handle.
func (s *Service) server() string {
	if u, err := url.Parse(s.d.BaseURL); err == nil && u.Host != "" {
		return u.Host
	}
	return s.d.BaseURL
}

// link is a copy's address: /p/ for public, /s/ for a person,
// at the address the request came in on when the server is in Local mode
// (linkbase), else at the server's own.
func (s *Service) link(ctx context.Context, c *Copy) string { return s.base(ctx) + c.path() }

func (s *Service) base(ctx context.Context) string {
	if b := linkbase.From(ctx); b != "" {
		return b
	}
	return s.d.BaseURL
}

func (s *Service) tx(ctx context.Context, fn func(r Repo, rec *recorder) error) error {
	rec := &recorder{batch: s.d.Publisher.Batch()}
	return eventlog.InTx(ctx, rec.batch, s.d.Store.InTx, func(r Repo) error {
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
	_, err := rc.batch.Append(ctx, rc.repo, eventlogdomain.Event{Owner: owner, Kind: kind, ThreadID: artifactID, RefID: ref, At: at})
	return err
}
