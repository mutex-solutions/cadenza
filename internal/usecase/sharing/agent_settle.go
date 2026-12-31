package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const (
	settleTime = 5 * time.Second // to store how an allow ended
	// recordTime is to record a copy its source made. It may have to be
	// removed there again, which is a call of its own.
	recordTime = time.Minute
)

// outlast is ctx for what has to be stored even when the caller went away,
// for at most d.
func outlast(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), d)
}

// confirmedRequest reports whether the copy req makes is there, also one
// it finished that an earlier send began.
func confirmedRequest(ctx context.Context, r CopyRepo, req *sharingdomain.PublishRequest) (bool, error) {
	sent, id, err := requestCopy(ctx, r, req)
	if err == nil && sent == nil {
		if sent, err = r.SentBySend(ctx, req.Owner, id); kernel.Is(err, kernel.KindNotFound) {
			sent, err = nil, nil
		}
	}
	return sent != nil && !sent.Removed() && !sent.Unfinished(), err
}

// settleInterrupted ends an allow the server stopped in, and reports whether
// req has to be read again. It never sends anything: if the copy is there the
// yes is recorded, and else the owner is asked again, or the request closes as
// after any copy that failed. An allow under way holds its claim and is left
// alone. What can't be settled now still waits, and the next read tries again.
func (s *Service) settleInterrupted(ctx context.Context, req *sharingdomain.PublishRequest) bool {
	if req.Status != sharingdomain.RequestPublishing || !s.claim(req.ID) {
		return false
	}
	defer s.unclaim(req.ID)
	ctx, cancel := outlast(ctx, settleTime)
	defer cancel()
	now, err := s.d.Store.GetPublishRequest(ctx, req.Owner, req.ID)
	if err == nil && now.Status == sharingdomain.RequestPublishing {
		err = s.afterFailedSend(ctx, now.Owner, now, nil)
	}
	if err != nil {
		s.log.WarnContext(ctx, "settling an interrupted allow", "request", req.ID, "error", err)
	}
	return true
}

// waitingRequests are the requests that wait for the owner, once the
// interrupted ones are settled. A yes may close others too, so all are read again.
func (s *Service) waitingRequests(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.PublishRequest, error) {
	reqs, err := s.d.Store.ListOpenPublishRequests(ctx, owner)
	if err != nil {
		return nil, err
	}
	settled := false
	for i := range reqs {
		settled = s.settleInterrupted(ctx, &reqs[i]) || settled
	}
	if settled {
		return s.d.Store.ListOpenPublishRequests(ctx, owner)
	}
	return reqs, nil
}
