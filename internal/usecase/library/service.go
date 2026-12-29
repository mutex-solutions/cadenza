package library

import (
	"context"
	"log/slog"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/pkg/linkbase"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// Service implements the library's use cases.
type Service struct {
	store     Store
	files     Files
	templates Templates
	render    Renderer
	clock     kernel.Clock
	pub       Publisher
	perms     Permissions
	sessions  Sessions
	quota     Quota
	newNotes  NewNotes
	baseURL   string // public URL of the web app, for links in outputs
	// publicURL is the API's public address, which serves the shared copy pages.
	publicURL string
	log       *slog.Logger
	// unversioned is in memory: one server runs per database.
	unversioned unversionedSaves
	// draftSearches is in memory for the same reason.
	draftSearches turns
	// pendingAfter is the last pending file Sweep tried when it stopped early.
	// Sweeps may overlap, so each works on its own copy.
	pendingAfter atomic.Value
	// unfolds replaces the limits on an opened artifact in tests.
	unfolds unfoldLimits
	// down says whether an admin took down a path of this server; nil: none is.
	down func(path string) bool
}

// UseTakedowns gives the service what is taken down, asked for every small
// picture of a copy: it must answer from memory.
func (s *Service) UseTakedowns(down func(path string) bool) { s.down = down }

// Deps are the Service's collaborators.
type Deps struct {
	Store     Store
	Files     Files
	Templates Templates
	Renderer  Renderer
	Clock     kernel.Clock
	Publisher Publisher
	// Permissions decides what agents may read.
	Permissions Permissions
	// Sessions finds the session holding a thread (the access context).
	Sessions Sessions
	// Quota refuses a new artifact over the account's limit; nil for none.
	Quota Quota
	// NewNotes says how a new note starts when its app doesn't; nil: it
	// follows the access level.
	NewNotes NewNotes
	BaseURL  string
	// PublicURL is the API's public address, serving /s/<slug> shared copies.
	// Empty falls back to BaseURL.
	PublicURL string
	// Log records sweep failures; nil discards them.
	Log *slog.Logger
}

// NewService returns the library service over its ports.
func NewService(d Deps) *Service {
	publicURL := strings.TrimRight(d.PublicURL, "/")
	if publicURL == "" {
		publicURL = strings.TrimRight(d.BaseURL, "/")
	}
	log := d.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Service{store: d.Store, files: d.Files, templates: d.Templates, render: d.Renderer,
		clock: d.Clock, pub: d.Publisher, perms: d.Permissions, sessions: d.Sessions, quota: d.Quota, newNotes: d.NewNotes,
		baseURL: strings.TrimRight(d.BaseURL, "/"), publicURL: publicURL, log: log}
}

// sharedURL is the public page of an accepted copy: at the address the
// request came in on when the server is in Local mode (linkbase), else at
// the public URL.
func (s *Service) sharedURL(ctx context.Context, slug string) string {
	if b := linkbase.From(ctx); b != "" {
		return b + "/s/" + slug
	}
	return s.publicURL + "/s/" + slug
}

// threadURL is the artifact's canonical address.
func (s *Service) threadURL(id string) string { return s.baseURL + "/a/" + id }

// tx runs fn in a transaction and hands the events it recorded to the bus
// after commit, in sequence order (see eventlog.Bus).
func (s *Service) tx(ctx context.Context, fn func(r Repo, rec *recorder) error) error {
	rec := &recorder{batch: s.pub.Batch()}
	return eventlog.InTx(ctx, rec.batch, s.store.InTx, func(r Repo) error {
		rec.repo = r
		return fn(r, rec)
	})
}

// txWithFiles is tx for a change by x that uses files. fn calls record
// once it holds its locks: the files are the owner's, and count against their
// account, only if the change is stored. refs hold the previews too; one that is
// refused is a files.RefusedFile.
func (s *Service) txWithFiles(ctx context.Context, x Reach, refs []media.FileRef, fn func(r Repo, rec *recorder, record files.RecordFiles) error) error {
	return s.txAfterFiles(ctx, x, refs, nil, fn)
}

// Prepare reads confirmed files while their grants are held, before opening the transaction.
func (s *Service) txAfterFiles(ctx context.Context, x Reach, refs []media.FileRef, prepare func() error, fn func(r Repo, rec *recorder, record files.RecordFiles) error) error {
	confirm := func(store func(files.RecordFiles) error) error { return s.files.ConfirmWith(ctx, x.owner, refs, store) }
	if !x.Owned() {
		// They uploaded the files to their own account; the owner gets them too.
		confirm = func(store func(files.RecordFiles) error) error {
			return s.files.ConfirmFor(ctx, x.caller, x.owner, refs, store)
		}
	}
	return confirm(func(record files.RecordFiles) error {
		if prepare != nil {
			if err := prepare(); err != nil {
				return err
			}
		}
		return s.tx(ctx, func(r Repo, rec *recorder) error {
			if x.Owned() {
				return fn(r, rec, record)
			}
			return fn(r, rec, func(ctx context.Context, to files.Recorder) error {
				m := &metered{Recorder: to, uses: r, owner: x.owner}
				if err := record(ctx, m); err != nil {
					return err
				}
				if err := keepFiles(ctx, r, x.caller, refs); err != nil {
					return err
				}
				return s.countUse(ctx, r, x, MemberUse{Bytes: m.bytes}, s.clock.Now())
			})
		})
	})
}

// recorder appends events inside a transaction through its batch.
type recorder struct {
	repo  Repo
	batch *eventlog.Batch
}

func (rc *recorder) add(ctx context.Context, e eventlogdomain.Event) (int64, error) {
	e, err := rc.batch.Append(ctx, rc.repo, e)
	return e.Seq, err
}

// checkTitle validates an artifact's title as it would be stored.
func checkTitle(title string, required bool) error {
	if required && strings.TrimSpace(title) == "" {
		return kernel.Invalid("title is required")
	}
	return kernel.CheckTitle("title", title, MaxTitle)
}

// checkText validates a required or optional text field's length.
func checkText(field, v string, required bool, limit int) error {
	if required && strings.TrimSpace(v) == "" {
		return kernel.Invalid("%s is required", field)
	}
	if utf8.RuneCountInString(v) > limit {
		return kernel.Invalid("%s is too long (%d characters; the limit is %d)", field, utf8.RuneCountInString(v), limit)
	}
	return nil
}
