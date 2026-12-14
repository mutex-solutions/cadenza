package permission

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/eventlog"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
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
func (s *Service) Policy(ctx context.Context, v Viewer, artifactID string) (*Policy, error) {
	return policyFrom(ctx, s.store, v, artifactID)
}

func policyFrom(ctx context.Context, r Repo, v Viewer, artifactID string) (*Policy, error) {
	level, settings, grants, err := r.PolicyFor(ctx, v, artifactID)
	if err != nil {
		return nil, err
	}
	return NewPolicy(v, level, settings, grants), nil
}

// Request is agent session v asking to read a (R8). Readable needs no
// request; unseen is "not found", worded as for a missing artifact. A repeat
// merges into the open request (R10). Muted sessions and machines, and
// sessions or machines at their limit, are refused (R12, R70).
func (s *Service) Request(ctx context.Context, v Viewer, a Artifact, reason string) (spec.OpenRequestOutput, error) {
	p, err := s.Policy(ctx, v, a.ID)
	if err != nil {
		return spec.OpenRequestOutput{}, err
	}
	switch p.Decide(a) {
	case Unseen:
		return spec.OpenRequestOutput{}, NotFound(a.ID)
	case Read:
		return spec.OpenRequestOutput{Status: spec.OpenReadable}, nil
	}
	now := s.clock.Now()
	req, err := NewRequest(v, a.ID, reason, now)
	if err != nil {
		return spec.OpenRequestOutput{}, err
	}
	out := spec.OpenRequestOutput{Status: spec.OpenWaiting, RequestID: req.ID}
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if m, err := r.Muted(ctx, v.Owner, v.SessionID, v.MachineID); err != nil || m {
			return orErr(err, muted())
		}
		prev, err := r.OpenRequest(ctx, v.Owner, v.SessionID, a.ID)
		switch {
		case err == nil && !prev.Expire(now):
			out.RequestID = prev.ID
			return nil
		case err == nil:
			if err := r.UpdateRequest(ctx, prev); err != nil {
				return err
			}
		case !kernel.Is(err, kernel.KindNotFound):
			return err
		}
		forSession, forMachine, err := r.CountOpenRequests(ctx, v.Owner, v.SessionID, v.MachineID, now)
		if err != nil {
			return err
		}
		if err := CheckLimits(forSession, forMachine); err != nil {
			return err
		}
		if err := r.CreateRequest(ctx, req); err != nil {
			return err
		}
		return rec.add(ctx, eventlog.Event{Owner: v.Owner, Kind: spec.EventAccessRequested, ThreadID: a.ID, RefID: req.ID,
			SessionID: v.SessionID, At: now})
	})
	return out, err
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

func (rc *recorder) add(ctx context.Context, e eventlog.Event) error {
	_, err := rc.batch.Append(ctx, rc.repo, e)
	return err
}

func (s *Service) event(owner kernel.OwnerID, kind, artifactID, ref string, at time.Time) eventlog.Event {
	return eventlog.Event{Owner: owner, Kind: kind, ThreadID: artifactID, RefID: ref, At: at}
}
