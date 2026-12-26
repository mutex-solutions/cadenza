package permission

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// MemberRequests ends pending requests in the transaction that closes access.
type MemberRequests interface {
	eventlog.Appender
	ExpireMemberRequests(ctx context.Context, owner kernel.OwnerID, id string, person kernel.OwnerID) ([]MemberRequest, error)
}

// MemberRequest identifies the waiting session to notify.
type MemberRequest struct {
	Person        kernel.OwnerID
	SessionID, ID string
}

// MemberAccess names one member of an original, or all when it closes.
type MemberAccess struct {
	Owner, Person kernel.OwnerID
	ArtifactID    string
}

// EndRequests wakes the agents whose requests this change expires.
func (m MemberAccess) EndRequests(ctx context.Context, r MemberRequests, batch *eventlog.Batch, now time.Time) error {
	closed, err := r.ExpireMemberRequests(ctx, m.Owner, m.ArtifactID, m.Person)
	if err != nil {
		return err
	}
	for _, req := range closed {
		e := eventlogdomain.Event{Owner: req.Person, SessionID: req.SessionID, Kind: eventlogdomain.EventAccessDecided, ThreadID: m.ArtifactID, RefID: req.ID, At: now}
		if _, err := batch.Append(ctx, r, e); err != nil {
			return err
		}
	}
	return nil
}
