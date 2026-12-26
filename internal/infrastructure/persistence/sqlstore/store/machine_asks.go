package store

// What a removed machine's agents still asked the owner, and how it closes.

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
	for _, id := range ids {
		if _, err := r.q.LockThread(ctx, db.LockThreadParams{OwnerID: string(owner), ID: id}); err != nil {
			return wrap(err, "lock the machine's artifacts")
		}
	}
	return nil
}

// closeMachineAsks closes what a removed machine's sessions still asked the
// owner: their questions, and their requests to publish or send.
func (r *repo) closeMachineAsks(ctx context.Context, owner kernel.OwnerID, machineID string, at time.Time) ([]access.EndedAccess, error) {
	questions, err := r.q.CloseMachineQuestions(ctx, db.CloseMachineQuestionsParams{OwnerID: string(owner), MachineID: machineID, ClosedAt: nullMS(&at)})
	if err != nil {
		return nil, wrap(err, "close the machine's questions")
	}
	shares, err := r.q.CloseMachinePublishRequests(ctx, db.CloseMachinePublishRequestsParams{OwnerID: string(owner), MachineID: machineID, DecidedAt: ms(at)})
	if err != nil {
		return nil, wrap(err, "close the machine's publish requests")
	}
	out := make([]access.EndedAccess, 0, len(questions)+len(shares))
	for _, q := range questions {
		out = append(out, access.EndedAccess{Kind: eventlogdomain.EventQuestionChanged, ArtifactID: q.ThreadID, RefID: q.ID, SessionID: q.SessionID,
			QuestionNo: int(q.Ordinal)})
	}
	for _, p := range shares {
		out = append(out, access.EndedAccess{Kind: sharingdomain.EventPublishDecided, ArtifactID: p.ArtifactID, RefID: p.ID, SessionID: p.SessionID})
	}
	return out, nil
}
