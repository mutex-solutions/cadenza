package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A host with another key is another connection and has another id. What is
// there already moves along; what is still to go out has to be chosen again.

// replaceHost stores h, which got another key, in the place of the host with
// the id old. Agents' requests that wait for an answer close: the owner was
// shown them for the old one, and the agents ask again.
func (s *Service) replaceHost(ctx context.Context, r Repo, rec *recorder, old string, h *sharingdomain.Host) error {
	if err := settledOn(ctx, r, old, h); err != nil {
		return err
	}
	waiting, err := r.ListOpenPublishRequests(ctx, h.Owner)
	if err != nil {
		return err
	}
	for i := range waiting {
		if x := &waiting[i]; x.HostID == old && x.Status == sharingdomain.RequestPublishing && !s.claimed(x.ID) {
			if err := s.endInterrupted(ctx, r, rec, x); err != nil {
				return err
			}
		}
	}
	if err := carryRefusals(ctx, r, old, h); err != nil {
		return err
	}
	// Noted before it is stored: who finds the old host gone knows why.
	s.noteReplaced(h.Owner, old, h.ID)
	if err := r.ReplaceShareHost(ctx, old, h); err != nil {
		return err
	}
	for i := range waiting {
		if waiting[i].HostID != old {
			continue
		}
		if err := closeUnanswered(ctx, r, rec, &waiting[i], s.d.Clock.Now()); err != nil {
			return err
		}
	}
	return nil
}

// endInterrupted settles an allow the server stopped in: it is allowed if its
// copy is there, and else it closes. One that may have arrived is not
// confirmed, and settledOn refused the key for it.
func (s *Service) endInterrupted(ctx context.Context, r Repo, rec *recorder, req *sharingdomain.PublishRequest) error {
	confirmed, err := confirmedRequest(ctx, r, req)
	if err != nil {
		return err
	}
	now := s.d.Clock.Now()
	if confirmed {
		req.Status = sharingdomain.RequestAllowed
	} else {
		req.Status, req.DecidedAt = sharingdomain.RequestExpired, now
	}
	if err := r.FinishPublishRequest(ctx, req); err != nil {
		return err
	}
	return rec.add(ctx, req.Owner, sharingdomain.EventPublishDecided, req.ArtifactID, req.ID, now)
}

// carryRefusals has the owner's no to a place on the host with the id old
// count on h too. The request it answered stays with the old one, where Undo
// can't open it any more; h gets a no of its own that no session asked for,
// which moves along from then on.
func carryRefusals(ctx context.Context, r Repo, old string, h *sharingdomain.Host) error {
	refused, err := r.ListRefusedOnHost(ctx, h.Owner, old)
	if err != nil {
		return err
	}
	type place struct{ artifact, dest, to string }
	last := map[place]bool{} // the newest no to a place comes first
	for _, no := range refused {
		at := place{no.ArtifactID, no.Dest, sharingdomain.Address(no.To)}
		if last[at] {
			continue
		}
		last[at] = true
		if no.SessionID == "" {
			continue
		}
		no.ID, no.HostID, no.SessionID, no.MachineID, no.Reason = kernel.NewID("pr"), h.ID, "", "", ""
		if err := r.CreatePublishRequest(ctx, &no); err != nil {
			return err
		}
	}
	return nil
}

// holdHost keeps the host with this id from being replaced or removed until
// the transaction ends, and reports whether it is there; "" is this server.
// It takes the account's lock, which comes before every other.
func holdHost(ctx context.Context, r Repo, owner kernel.OwnerID, id string) (bool, error) {
	if id == "" {
		return true, nil
	}
	if err := r.LockOwner(ctx, owner); err != nil {
		return false, err
	}
	_, err := r.GetShareHost(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	return err == nil, err
}

// hostMoves are the ids an account's hosts got with another key, by the one
// before, while something of the account was under way.
type hostMoves struct {
	users int
	next  map[string]string
}

// followHosts keeps what replaceHost notes for owner until done.
func (s *Service) followHosts(owner kernel.OwnerID) (done func()) {
	s.claimsMu.Lock()
	defer s.claimsMu.Unlock()
	m := s.moves[owner]
	if m == nil {
		m = &hostMoves{next: map[string]string{}}
		s.moves[owner] = m
	}
	m.users++
	return func() {
		s.claimsMu.Lock()
		defer s.claimsMu.Unlock()
		if m.users--; m.users == 0 {
			delete(s.moves, owner)
		}
	}
}

func (s *Service) noteReplaced(owner kernel.OwnerID, old, next string) {
	s.claimsMu.Lock()
	defer s.claimsMu.Unlock()
	if m := s.moves[owner]; m != nil {
		m.next[old] = next
	}
}

// replacedBy is the id the host got with another key while the caller's action
// was under way, "" for none.
func (s *Service) replacedBy(owner kernel.OwnerID, id string) string {
	s.claimsMu.Lock()
	defer s.claimsMu.Unlock()
	if m := s.moves[owner]; m != nil {
		return m.next[id]
	}
	return ""
}

// followHost gives sent, a copy its source made just now, the id its host has
// by now. It takes the account's lock, so the host isn't replaced before sent
// is recorded.
func (s *Service) followHost(ctx context.Context, r Repo, sent *sharingdomain.Sent) error {
	for {
		there, err := holdHost(ctx, r, sent.Owner, sent.HostID)
		if err != nil || there {
			return err
		}
		next := s.replacedBy(sent.Owner, sent.HostID)
		if next == "" {
			return nil // it was removed
		}
		sent.HostID = next
	}
}
