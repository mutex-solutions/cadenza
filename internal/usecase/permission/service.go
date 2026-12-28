package permission

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// Service runs the permission use cases: the check agents' calls go
// through, access requests, and the owner's choices.
type Service struct {
	store     Store
	artifacts Artifacts
	sessions  Sessions
	clock     kernel.Clock
	pub       Publisher
}

// Deps are the Service's collaborators.
type Deps struct {
	Store     Store
	Artifacts Artifacts
	Sessions  Sessions
	Clock     kernel.Clock
	Publisher Publisher
}

// NewService returns the permission service over its ports.
func NewService(d Deps) *Service {
	return &Service{store: d.Store, artifacts: d.Artifacts, sessions: d.Sessions, clock: d.Clock, pub: d.Publisher}
}

// Policy loads what decides v's reads of the artifacts, in one query. It
// knows nothing of others and calls them unseen.
func (s *Service) Policy(ctx context.Context, v permissiondomain.Viewer, artifactIDs ...string) (*permissiondomain.Policy, error) {
	return policyFrom(ctx, s.store, v, artifactIDs...)
}

func policyFrom(ctx context.Context, r Repo, v permissiondomain.Viewer, artifactIDs ...string) (*permissiondomain.Policy, error) {
	ctx, endSpan := tracework.Start(ctx, "permission.policy")
	defer endSpan()
	d, err := r.PolicyFor(ctx, v, artifactIDs...)
	if err != nil {
		return nil, err
	}
	return permissiondomain.NewPolicy(v, d), nil
}

// Request is agent session v asking to read a. Readable needs no request;
// unseen is "not found", worded as for a missing artifact. A repeat merges
// into the open request, and after a no it is told no again until the owner
// changes access. Muted sessions and machines, and sessions or machines at
// their limit, are refused. With edit it asks to add versions too: being able
// to read is not enough then, and the owner's View only answers "readable".
func (s *Service) Request(ctx context.Context, v permissiondomain.Viewer, a permissiondomain.Artifact, reason string, edit bool) (OpenRequestOutput, error) {
	p, err := s.Policy(ctx, v, a.ID)
	if err != nil {
		return OpenRequestOutput{}, err
	}
	d := p.Decide(a)
	switch {
	case d == permissiondomain.Unseen:
		return OpenRequestOutput{}, NotFound(a.ID)
	case edit && !a.Editable:
		return OpenRequestOutput{}, notEditable(a.ID)
	case edit && p.MayEdit(a):
		return OpenRequestOutput{Status: permissiondomain.OpenEditable, Wants: WantsEdit}, nil
	case !edit && d == permissiondomain.Read:
		return OpenRequestOutput{Status: permissiondomain.OpenReadable}, nil
	}
	now := s.clock.Now()
	req, err := NewRequest(v, a.ID, reason, edit, now)
	if err != nil {
		return OpenRequestOutput{}, err
	}
	var out OpenRequestOutput
	run := func() error {
		return s.tx(ctx, func(r Repo, rec *recorder) error {
			// Either the level change sees this request or the request sees
			// the new level when it rechecks the original.
			if a.Shared {
				if err := r.LockOwner(ctx, v.Owner); err != nil {
					return err
				}
			}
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
	return asked(out, edit, d == permissiondomain.Read), err
}

// asked is a request's answer as the agent that asked to edit reads it: a
// no leaves it reading what it could already read.
func asked(out OpenRequestOutput, edit, readable bool) OpenRequestOutput {
	if !edit || out.Status == "" {
		return out
	}
	out.Wants = WantsEdit
	if out.Status == permissiondomain.OpenDenied && readable {
		out.Status = permissiondomain.OpenReadable
	}
	return out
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
	out := OpenRequestOutput{Status: r.AgentStatus(s.clock.Now()), RequestID: r.ID}
	if !r.WantsEdit || out.Status != permissiondomain.OpenDenied {
		return asked(out, r.WantsEdit, false), nil
	}
	readable, err := s.readable(ctx, v, r.ArtifactID)
	return asked(out, true, readable), err
}

// readable reports whether v can read the artifact now; a deleted one isn't.
func (s *Service) readable(ctx context.Context, v permissiondomain.Viewer, artifactID string) (bool, error) {
	a, err := s.artifacts.Artifact(ctx, v.Owner, artifactID)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	p, err := s.Policy(ctx, v, artifactID)
	return err == nil && p.Decide(a) == permissiondomain.Read, err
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
		return OpenRequestOutput{}, orErr(err, SessionEnded())
	}
	if m, err := r.Muted(ctx, req.Owner, req.SessionID, req.MachineID); err != nil || m {
		return OpenRequestOutput{}, orErr(err, muted())
	}
	a, err := req.lockTarget(ctx, r)
	if err != nil {
		return OpenRequestOutput{}, err
	}
	if a.Shared {
		covered, err := req.covered(ctx, r, a)
		if err != nil {
			return OpenRequestOutput{}, err
		}
		if covered {
			return OpenRequestOutput{Status: permissiondomain.OpenReadable}, nil
		}
	}
	if out, err := s.standing(ctx, r, rec, req); err != nil || out != nil {
		return orZero(out), err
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

// standing is the answer req already has, or nil when it is a new request:
// the session's open request for the artifact, which it merges into, or the
// owner's no, which stands until the owner changes access.
func (s *Service) standing(ctx context.Context, r Repo, rec *recorder, req *Request) (*OpenRequestOutput, error) {
	prev, err := r.OpenRequest(ctx, req.Owner, req.SessionID, req.ArtifactID)
	switch {
	case err == nil && !prev.Expire(req.CreatedAt):
		out, err := s.merge(ctx, r, rec, prev, req)
		return &out, err
	case err == nil:
		if err := r.UpdateRequest(ctx, prev); err != nil {
			return nil, err
		}
	case !kernel.Is(err, kernel.KindNotFound):
		return nil, err
	}
	denied, err := r.DeniedRequest(ctx, req.Owner, req.SessionID, req.ArtifactID, req.WantsEdit)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &OpenRequestOutput{Status: permissiondomain.OpenDenied, RequestID: denied.ID}, nil
}

// merge answers a repeat with the open request it merges into. A reason the
// repeat gives replaces the stored one, so the owner's card shows it, and a
// repeat that asks to edit turns a request to read into one to edit.
func (s *Service) merge(ctx context.Context, r Repo, rec *recorder, open, repeat *Request) (OpenRequestOutput, error) {
	out := OpenRequestOutput{Status: permissiondomain.OpenWaiting, RequestID: open.ID}
	more := repeat.WantsEdit && !open.WantsEdit
	if !more && (repeat.Reason == "" || repeat.Reason == open.Reason) {
		return out, nil
	}
	open.WantsEdit = open.WantsEdit || repeat.WantsEdit
	if repeat.Reason != "" {
		open.Reason = repeat.Reason
	}
	if err := r.SetRequestReason(ctx, open); err != nil {
		return OpenRequestOutput{}, err
	}
	return out, rec.add(ctx, s.event(open.Owner, eventlogdomain.EventAccessChanged, open.ArtifactID, open.ID, repeat.CreatedAt))
}

func orZero(out *OpenRequestOutput) OpenRequestOutput {
	if out == nil {
		return OpenRequestOutput{}
	}
	return *out
}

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

// changed records what the owner changed about who may read or edit an
// artifact: its event, and its line in the artifact's trace.
func (rc *recorder) changed(ctx context.Context, e eventlogdomain.Event) error {
	if err := rc.add(ctx, e); err != nil {
		return err
	}
	l, ok := librarydomain.AccessLine(e)
	if !ok {
		return kernel.Internal(nil, "%s is no change of access", e.Kind)
	}
	if err := l.Check(); err != nil {
		return err
	}
	return rc.repo.AddTrace(ctx, l)
}

func (s *Service) event(owner kernel.OwnerID, kind, artifactID, ref string, at time.Time) eventlogdomain.Event {
	return eventlogdomain.Event{Owner: owner, Kind: kind, ThreadID: artifactID, RefID: ref, At: at}
}
