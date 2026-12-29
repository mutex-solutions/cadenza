package account

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// Config is how the server's operator set accounts up (CADENZA_* settings).
type Config struct {
	FairUseOff bool
	// ModeEnv is CADENZA_MODE: "local" or "public" locks the mode; "" lets
	// the setting decide.
	ModeEnv string
	// DefaultMode is the startup mode resolved from the environment and
	// addresses. It applies when neither ModeEnv nor a stored setting
	// chooses the mode.
	DefaultMode string
	PublicURL   string
	// PublicAddress names the public URL or listen address setting when the
	// server is reachable publicly, or "" when both are private.
	PublicAddress string
	// OpenSignup is CADENZA_SIGNUP=open: in Public mode an emailed code
	// is enough for an account.
	OpenSignup bool
	// DefaultQuota applies to accounts without their own.
	DefaultQuota Quota
	// InvitesPerDay limits each inviter; 0 means DefaultInvitesPerDay.
	InvitesPerDay int
	// ImportMaxBytes caps an import's upload below MaxImportBytes; 0 for
	// no lower cap.
	ImportMaxBytes int64
	// UpdateCheck is CADENZA_UPDATE_CHECK, off when DO_NOT_TRACK is set:
	// UpdateCheckOn or UpdateCheckLog; anything else is off.
	UpdateCheck string
	// UpdateCheckAsks keeps the update check off until an admin says yes
	// (UpdateCheckDefaultOn).
	UpdateCheckAsks bool
}

// Deps are the Service's collaborators. Archive, Blobs, Mailer and Remover
// may be nil; the calls that need them then say so.
type Deps struct {
	Bus      *eventlog.Bus
	Store    Store
	Settings Settings
	Mailer   Mailer
	Archive  Archive
	Blobs    Blobs
	Sweeper  BlobSweeper
	Remover  Remover
	Renderer Renderer
	// Updates is nil in a build that can't sign the update check's request.
	Updates Updates
	// Place names the database; nil when nothing can tell it from a copy.
	Place  Place
	Clock  kernel.Clock
	Config Config
	// Log is for what goes wrong after an action succeeded; nil drops it.
	Log *slog.Logger
}

// Service implements the account use cases. The mode and the suspended
// accounts are kept in memory, read on every request without a query, and
// changed only through the Service (one server process per database).
type Service struct {
	d         Deps
	mode      atomic.Value // string
	modeMu    sync.RWMutex // SetMode and HoldMode
	mu        sync.RWMutex
	suspended map[kernel.OwnerID]bool
	quotas    map[kernel.OwnerID]Quota         // accounts with their own limits
	exports   map[kernel.OwnerID][]*lastExport // oldest first (remember)
	exporting map[kernel.OwnerID]string        // the id of the export running now (StartExport)
	deleting  map[kernel.OwnerID]bool          // accounts deleting themselves now (startDeleteSelf)
	// onDisable ends a disabled account's sign-ins and keys (OnDisable).
	onDisable func(ctx context.Context, id kernel.OwnerID) error
	// rereading orders the reads that keep suspended and quotas as stored
	// (readSuspended, readQuota).
	rereading sync.Mutex
	// unended are the accounts whose sign-ins could not all be ended (endSignIns).
	unended map[kernel.OwnerID]bool
	// onRemoved tells the readers of a copy a report removed (OnCopyRemoved).
	onRemoved func(ctx context.Context, owner kernel.OwnerID, ref string) error
	// onReport tells the admins about a stored report (OnReport).
	onReport         func(ctx context.Context, id string, by kernel.OwnerID)
	onHandle         func(ctx context.Context, id kernel.OwnerID, handle string) error // OnHandleImported
	canAcceptInvites func(context.Context) (bool, error)
	// signedUp and invited count the accounts made since the server started
	// (SignedUp, Invited).
	signedUp, invited atomic.Int64
	// syncMu orders merges of synced settings (settings_sync.go).
	syncMu sync.Mutex
	// The update check (updatecheck.go). updateMu guards the rest and is held
	// while a request is on its way.
	updateMu       sync.Locker
	updateFailed   bool          // the last look found no database
	updateCounting bool          // the running time since updateMark counts
	updateMark     time.Duration // running at the last look
	updateSender   string        // this process, in the database
	updateAsking   atomic.Bool   // a request of this process may be on its way
	// running is how long this process has been running, whatever the clock
	// says; updatePause waits. Tests replace both.
	running     func() time.Duration
	updatePause func(context.Context, time.Duration) error
	// importing are the accounts with an import running (StartImport).
	importMu  sync.Mutex
	importing map[kernel.OwnerID]*importPlace
	// importCheckTime replaces importCheckTime in tests.
	importCheckTime time.Duration
}

// FairUse reports whether the fixed invitation and contribution rates apply.
func (s *Service) FairUse() bool { return !s.d.Config.FairUseOff }

// DefaultQuota is the limits of accounts without their own.
func (s *Service) DefaultQuota() Quota { return s.d.Config.DefaultQuota }

// NewService returns the service; call Load before serving.
func NewService(d Deps) *Service {
	if d.Bus == nil {
		d.Bus = eventlog.NewBus(0)
	}
	if d.Config.InvitesPerDay <= 0 {
		d.Config.InvitesPerDay = DefaultInvitesPerDay
	}
	if d.Log == nil {
		d.Log = slog.New(slog.DiscardHandler)
	}
	if d.Place == nil {
		d.Place = func(context.Context) (string, error) { return "", nil }
	}
	started := time.Now()
	s := &Service{d: d, updateMu: &sync.Mutex{}, updateSender: kernel.NewID("uc"), updatePause: pause,
		running:   func() time.Duration { return time.Since(started) },
		suspended: map[kernel.OwnerID]bool{}, quotas: map[kernel.OwnerID]Quota{},
		unended:   map[kernel.OwnerID]bool{},
		exports:   map[kernel.OwnerID][]*lastExport{},
		exporting: map[kernel.OwnerID]string{},
		deleting:  map[kernel.OwnerID]bool{},
		importing: map[kernel.OwnerID]*importPlace{}}
	s.mode.Store(s.defaultMode())
	return s
}

func pause(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Load reads the mode, the suspended accounts and the quotas, and gives every v0.1
// owner an account: the first one is the owner.
func (s *Service) Load(ctx context.Context) error {
	if err := s.adoptOwners(ctx); err != nil {
		return err
	}
	mode, err := s.storedMode(ctx)
	if err != nil {
		return err
	}
	s.mode.Store(mode)
	ids, err := s.d.Store.SuspendedAccounts(ctx)
	if err != nil {
		return err
	}
	quotas, err := s.d.Store.AllQuotas(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		s.suspended[id] = true
	}
	s.quotas = quotas
	return nil
}

// adoptOwners makes an account for each password owner without one.
func (s *Service) adoptOwners(ctx context.Context) error {
	return s.d.Store.InTx(ctx, func(r Repo) error {
		owners, err := r.OwnersWithoutAccount(ctx)
		if err != nil || len(owners) == 0 {
			return err
		}
		n, err := r.CountAccounts(ctx)
		if err != nil {
			return err
		}
		for i := range owners {
			a := owners[i]
			a.Role = RoleMember
			if n == 0 && i == 0 {
				a.Role = RoleOwner
			}
			if err := r.CreateAccount(ctx, &a); err != nil {
				return err
			}
		}
		return nil
	})
}

// Suspended reports whether an admin suspended the account. It reads memory
// only, so sign-in checks it on every request (access.Gate).
func (s *Service) Suspended(id kernel.OwnerID) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.suspended[id]
}

// Get returns one account.
func (s *Service) Get(ctx context.Context, id kernel.OwnerID) (*Account, error) {
	return s.get(ctx, id)
}

// get reads an account. A password owner made since Load (first-run setup,
// `cadenza-server owner`) gets its account on first use.
func (s *Service) get(ctx context.Context, id kernel.OwnerID) (*Account, error) {
	a, err := s.d.Store.GetAccount(ctx, id)
	if !kernel.Is(err, kernel.KindNotFound) {
		return a, err
	}
	if err := s.adoptOwners(ctx); err != nil {
		return nil, err
	}
	return s.d.Store.GetAccount(ctx, id)
}

// Me describes the signed-in person.
func (s *Service) Me(ctx context.Context, id kernel.OwnerID) (Me, error) {
	a, err := s.get(ctx, id)
	if err != nil {
		return Me{}, err
	}
	return Me{OwnerID: string(a.ID), Role: a.Role, Email: a.Email, PendingEmail: a.PendingEmail, Name: a.Name, Mode: s.Mode()}, nil
}

func (s *Service) log(ctx context.Context, r Repo, actor kernel.OwnerID, action, target, detail string) error {
	return r.AddAction(ctx, &Action{ID: kernel.NewID("al"), At: s.d.Clock.Now(), Actor: actor, Action: action,
		Target: target, Detail: detail})
}

// AdminLog is what admins did, newest first, with names for ids, for one admin.
func (s *Service) AdminLog(ctx context.Context, admin kernel.OwnerID) (AdminLog, error) {
	if err := s.CheckAdmin(ctx, admin); err != nil {
		return AdminLog{}, err
	}
	acts, err := s.d.Store.ListActions(ctx)
	if err != nil {
		return AdminLog{}, err
	}
	names, err := s.labels(ctx)
	if err != nil {
		return AdminLog{}, err
	}
	out := AdminLog{Items: []AdminAction{}}
	for _, a := range acts {
		target := a.Target
		if n, ok := names[kernel.OwnerID(target)]; ok {
			target = n
		}
		out.Items = append(out.Items, AdminAction{At: kernel.Millis(a.At), Actor: names[a.Actor], Action: a.Action,
			Target: target, Detail: a.Detail})
	}
	return out, nil
}

func (s *Service) labels(ctx context.Context) (map[kernel.OwnerID]string, error) {
	all, err := s.d.Store.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	return accountLabels(all), nil
}

func accountLabels(all []Account) map[kernel.OwnerID]string {
	out := make(map[kernel.OwnerID]string, len(all))
	for i := range all {
		out[all[i].ID] = all[i].Label()
	}
	return out
}
