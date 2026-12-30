package store

// What the agents of a removed machine, or one revoked session, still asked the
// owner, and how it closes.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// lockMachineArtifacts locks every artifact the removal changes something of.
// Answering, asking and deleting lock an artifact before its questions,
// grants and requests; changing those first here would deadlock with them.
// The machine's request lock, held already, keeps new ones from appearing.
func (r *repo) lockMachineArtifacts(ctx context.Context, owner kernel.OwnerID, machineID string) error {
	ids, err := r.q.MachineArtifacts(ctx, db.MachineArtifactsParams{OwnerID: string(owner), MachineID: machineID})
	if err != nil {
		return wrap(err, "list the machine's artifacts")
	}
	return r.lockArtifacts(ctx, owner, ids)
}

// lockSessionArtifacts is lockMachineArtifacts for one session that is revoked.
// It returns how many there are: with none, nothing of the session is open.
func (r *repo) lockSessionArtifacts(ctx context.Context, owner kernel.OwnerID, sessionID string) (int, error) {
	ids, err := r.q.SessionArtifacts(ctx, db.SessionArtifactsParams{OwnerID: string(owner), SessionID: sessionID})
	if err != nil {
		return 0, wrap(err, "list the session's artifacts")
	}
	return len(ids), r.lockArtifacts(ctx, owner, ids)
}

func (r *repo) lockArtifacts(ctx context.Context, owner kernel.OwnerID, ids []string) error {
	for _, id := range ids {
		if _, err := r.q.LockThread(ctx, db.LockThreadParams{OwnerID: string(owner), ID: id}); err != nil {
			return wrap(err, "lock an agent's artifacts")
		}
	}
	return nil
}

// closeMachineAsks closes what a removed machine's sessions still asked the
// owner: their questions, and their requests to publish or send.
func (r *repo) closeMachineAsks(ctx context.Context, owner kernel.OwnerID, machineID string, at time.Time) ([]access.EndedAccess, error) {
	questions, err := r.q.CloseMachineQuestions(ctx, db.CloseMachineQuestionsParams{OwnerID: string(owner), MachineID: machineID, ClosedAt: nullMS(&at)})
	r.returned(err, len(questions))
	if err := r.ended(err); err != nil {
		return nil, wrap(err, "close the machine's questions")
	}
	shares, err := r.q.CloseMachinePublishRequests(ctx, db.CloseMachinePublishRequestsParams{OwnerID: string(owner), MachineID: machineID, DecidedAt: ms(at)})
	r.returned(err, len(shares))
	if err := r.ended(err); err != nil {
		return nil, wrap(err, "close the machine's publish requests")
	}
	return endedAsks(questions, shares), nil
}

// closeSessionAsks is closeMachineAsks for one session that is revoked.
func (r *repo) closeSessionAsks(ctx context.Context, owner kernel.OwnerID, sessionID string, at time.Time) ([]access.EndedAccess, error) {
	sends, err := r.q.CloseSessionPublishRequests(ctx, db.CloseSessionPublishRequestsParams{OwnerID: string(owner), SessionID: sessionID, DecidedAt: ms(at)})
	r.returned(err, len(sends))
	if err := r.ended(err); err != nil {
		return nil, wrap(err, "close the session's publish requests")
	}
	shares := make([]db.CloseMachinePublishRequestsRow, 0, len(sends))
	for _, p := range sends {
		shares = append(shares, db.CloseMachinePublishRequestsRow(p))
	}
	return endedAsks(nil, shares), nil
}

func endedAsks(questions []db.CloseMachineQuestionsRow, shares []db.CloseMachinePublishRequestsRow) []access.EndedAccess {
	out := make([]access.EndedAccess, 0, len(questions)+len(shares))
	for _, q := range questions {
		out = append(out, access.EndedAccess{Kind: eventlogdomain.EventQuestionChanged, ArtifactID: q.ThreadID, RefID: q.ID, SessionID: q.SessionID,
			QuestionNo: int(q.Ordinal)})
	}
	for _, p := range shares {
		out = append(out, access.EndedAccess{Kind: sharingdomain.EventPublishDecided, ArtifactID: p.ArtifactID, RefID: p.ID, SessionID: p.SessionID})
	}
	return out
}
