package permission

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// Service runs the permission use cases: the check agents' calls go
// through, access requests, and the owner's choices.
type Service struct {
	store     Store
	artifacts Artifacts
	clock     kernel.Clock
	pub       Publisher
}

// Deps are the Service's collaborators.
type Deps struct {
	Store     Store
	Artifacts Artifacts
	Clock     kernel.Clock
	Publisher Publisher
}

// NewService returns the permission service over its ports.
func NewService(d Deps) *Service {
	return &Service{store: d.Store, artifacts: d.Artifacts, clock: d.Clock, pub: d.Publisher}
}

// Policy loads what decides v's reads, in one query: for one artifact, or
// for every artifact when artifactID is "".
func (s *Service) Policy(ctx context.Context, v permissiondomain.Viewer, artifactID string) (*permissiondomain.Policy, error) {
	return policyFrom(ctx, s.store, v, artifactID)
}

func policyFrom(ctx context.Context, r Repo, v permissiondomain.Viewer, artifactID string) (*permissiondomain.Policy, error) {
	level, settings, grants, err := r.PolicyFor(ctx, v, artifactID)
	if err != nil {
		return nil, err
	}
	return permissiondomain.NewPolicy(v, level, settings, grants), nil
}

// Request is agent session v asking to read a (R8). Readable needs no
// request; unseen is "not found", worded as for a missing artifact. A repeat
// merges into the open request (R10). Muted sessions and machines, and
// sessions or machines at their limit, are refused (R12, R70).
func (s *Service) Request(ctx context.Context, v permissiondomain.Viewer, a permissiondomain.Artifact, reason string) (OpenRequestOutput, error) {
	p, err := s.Policy(ctx, v, a.ID)
	if err != nil {
		return OpenRequestOutput{}, err
	}
	switch p.Decide(a) {
	case permissiondomain.Unseen:
		return OpenRequestOutput{}, NotFound(a.ID)
	case permissiondomain.Read:
		return OpenRequestOutput{Status: permissiondomain.OpenReadable}, nil
	}
	now := s.clock.Now()
	req, err := NewRequest(v, a.ID, reason, now)
	if err != nil {
		return OpenRequestOutput{}, err
	}
	var out OpenRequestOutput
	run := func() error {
		return s.tx(ctx, func(r Repo, rec *recorder) error {
			var err error
			out, err = s.requestIn(ctx, r, rec, req)
			return err
		})
	}
	// Two requests racing for the same session and artifact: the one that
	// lost the insert merges into the winner's.
	if err = run(); kernel.Is(err, kernel.KindConflict) {
		err = run()
	}
	return out, err
}

// RequestState is where v's own access request stands (cadenza open
// --wait). Another session's request, or none, is "not found".
func (s *Service) RequestState(ctx context.Context, v permissiondomain.Viewer, id string) (OpenRequestOutput, error) {
	r, err := s.store.GetRequest(ctx, v.Owner, id)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return OpenRequestOutput{}, err
	}
	if err != nil || r.SessionID != v.SessionID {
		return OpenRequestOutput{}, kernel.NotFound("access request %s not found", id).
			WithFix("run `cadenza open <id>` again to ask")
	}
	return OpenRequestOutput{Status: r.AgentStatus(s.clock.Now()), RequestID: r.ID}, nil
}

// requestIn stores the request inside the transaction, or merges it into
// the session's open one. The machine's lock comes first, so the counts
// against the limits see every request committed before.
func (s *Service) requestIn(ctx context.Context, r Repo, rec *recorder, req *Request) (OpenRequestOutput, error) {
	now := req.CreatedAt
	if err := r.LockRequests(ctx, req.Owner, req.MachineID); err != nil {
		return OpenRequestOutput{}, err
	}
	if live, err := r.SessionLive(ctx, req.Owner, req.SessionID); err != nil || !live {
		return OpenRequestOutput{}, orErr(err, sessionEnded())
	}
	if m, err := r.Muted(ctx, req.Owner, req.SessionID, req.MachineID); err != nil || m {
		return OpenRequestOutput{}, orErr(err, muted())
	}
	if err := checkArtifact(ctx, r, req.Owner, req.ArtifactID); err != nil {
		return OpenRequestOutput{}, err
	}
	prev, err := r.OpenRequest(ctx, req.Owner, req.SessionID, req.ArtifactID)
	switch {
	case err == nil && !prev.Expire(now):
		return OpenRequestOutput{Status: permissiondomain.OpenWaiting, RequestID: prev.ID}, nil
	case err == nil:
		if err := r.UpdateRequest(ctx, prev); err != nil {
			return OpenRequestOutput{}, err
		}
	case !kernel.Is(err, kernel.KindNotFound):
		return OpenRequestOutput{}, err
	}
	forSession, forMachine, err := r.CountOpenRequests(ctx, req.Owner, req.SessionID, req.MachineID, now)
	if err != nil {
		return OpenRequestOutput{}, err
	}
	if err := CheckLimits(forSession, forMachine); err != nil {
		return OpenRequestOutput{}, err
	}
	if err := r.CreateRequest(ctx, req); err != nil {
		return OpenRequestOutput{}, err
	}
	err = rec.add(ctx, eventlogdomain.Event{Owner: req.Owner, Kind: eventlogdomain.EventAccessRequested, ThreadID: req.ArtifactID, RefID: req.ID,
		SessionID: req.SessionID, At: now})
	return OpenRequestOutput{Status: permissiondomain.OpenWaiting, RequestID: req.ID}, err
}

// orErr returns err if it is set, else fallback.
func orErr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}

// tx runs fn in a transaction and hands the events it recorded to the bus
// after commit, in sequence order (see eventlog.Bus).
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

func (rc *recorder) add(ctx context.Context, e eventlogdomain.Event) error {
	_, err := rc.batch.Append(ctx, rc.repo, e)
	return err
}

func (s *Service) event(owner kernel.OwnerID, kind, artifactID, ref string, at time.Time) eventlogdomain.Event {
	return eventlogdomain.Event{Owner: owner, Kind: kind, ThreadID: artifactID, RefID: ref, At: at}
}
