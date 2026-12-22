package sqlite

// What a removed machine's agents still asked the owner, and how it closes.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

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
		out = append(out, access.EndedAccess{Kind: eventlogdomain.EventQuestionChanged, ArtifactID: q.ThreadID, RefID: q.ID, SessionID: q.SessionID})
	}
	for _, p := range shares {
		out = append(out, access.EndedAccess{Kind: sharingdomain.EventPublishDecided, ArtifactID: p.ArtifactID, RefID: p.ID, SessionID: p.SessionID})
	}
	return out, nil
}
