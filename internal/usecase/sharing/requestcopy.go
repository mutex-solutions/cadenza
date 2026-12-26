package sharing

import (
	"context"
	"errors"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// publishSentID is the first copy's stable id for one request, so a retried
// side effect finds the copy its first attempt recorded.
func publishSentID(reqID string) string { return kernel.DerivedID("sc", reqID) }

// requestCopy returns the last copy req made, nil for none, and the id its
// next one gets: that copy's own, or a new one once it was removed.
func requestCopy(ctx context.Context, r CopyRepo, req *sharingdomain.PublishRequest) (last *sharingdomain.Sent, id string, err error) {
	id = publishSentID(req.ID)
	for {
		x, err := r.GetSent(ctx, req.Owner, id)
		if kernel.Is(err, kernel.KindNotFound) {
			break
		}
		if err != nil {
			return nil, "", err
		}
		last = x
		if !x.Removed() {
			return last, id, nil
		}
		id = nextCopyID(id)
	}
	if last != nil || req.Status != sharingdomain.RequestAllowed {
		return last, id, nil
	}
	// The yes finished a copy that was there already, under that copy's own id.
	sent, err := r.ListActiveSent(ctx, req.Owner, req.ArtifactID)
	if err != nil {
		return nil, "", err
	}
	for i := range sent {
		if x := &sent[i]; !x.Unfinished() && madeFor(x, req) {
			return x, x.ID, nil
		}
	}
	return nil, id, nil
}

// madeFor says whether x is a copy of req's artifact for the place it named.
func madeFor(x *sharingdomain.Sent, req *sharingdomain.PublishRequest) bool {
	if req.Dest == sharingdomain.DestHost {
		return x.Audience == sharingdomain.AudiencePublic && x.HostID == req.HostID
	}
	return x.Audience == sharingdomain.AudiencePerson && x.HostID == req.HostID && sharingdomain.Address(x.To) == sharingdomain.Address(req.To)
}

// takeBackRefused removes the copy an earlier yes to req may have left on its
// source, whose answer was lost: only then is "not sent" true. The no stands
// either way.
func (s *Service) takeBackRefused(ctx context.Context, req *sharingdomain.PublishRequest) error {
	sent, _, err := requestCopy(ctx, s.d.Store, req)
	if err != nil || sent == nil || !sent.Unfinished() {
		return err
	}
	if err := s.remove(ctx, sent, library.ByPerson(req.Owner)); err != nil {
		problem, ok := errors.AsType[*kernel.Error](err)
		if !ok {
			return err
		}
		told := *problem
		told.Msg = "the agent is told no, but the copy you allowed before may have arrived and could not be taken back: " + problem.Msg
		told.Fix, told.Err = "remove it in Share", err
		return &told
	}
	return nil
}
