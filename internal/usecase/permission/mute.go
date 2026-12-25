package permission

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// AddMute refuses access requests from a live session or machine, from
// Settings rather than as the answer to a request. Muting the same one again
// returns the mute it already has.
func (s *Service) AddMute(ctx context.Context, owner kernel.OwnerID, in MuteInput) (MuteView, error) {
	m, err := NewMute(owner, in.Scope, in.SubjectID, s.clock.Now())
	if err != nil {
		return MuteView{}, err
	}
	var out MuteView
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := checkSubject(ctx, r, owner, m.Scope, m.SubjectID); err != nil {
			return err
		}
		if err := r.CreateMute(ctx, m); err != nil {
			return err
		}
		stored, err := storedMute(ctx, r, *m)
		if err != nil {
			return err
		}
		out = stored.Wire()
		if stored.ID != m.ID {
			return nil
		}
		return rec.add(ctx, s.event(owner, eventlogdomain.EventAccessChanged, "", m.ID, m.CreatedAt))
	})
	return out, err
}

// storedMute returns the mute kept for m's session or machine: m itself, or
// the one that was there before.
func storedMute(ctx context.Context, r Repo, m Mute) (Mute, error) {
	ms, err := r.ListMutes(ctx, m.Owner)
	if err != nil {
		return Mute{}, err
	}
	for _, x := range ms {
		if x.Scope == m.Scope && x.SubjectID == m.SubjectID {
			return x, nil
		}
	}
	return Mute{}, kernel.NotFound("mute for %s %s not found", m.Scope, m.SubjectID)
}

// Mutes lists the muted sessions and machines.
func (s *Service) Mutes(ctx context.Context, owner kernel.OwnerID) (MuteList, error) {
	ms, err := s.store.ListMutes(ctx, owner)
	out := MuteList{Mutes: make([]MuteView, 0, len(ms))}
	for _, m := range ms {
		out.Mutes = append(out.Mutes, m.Wire())
	}
	return out, err
}

// RemoveMute takes requests from a muted session or machine again.
func (s *Service) RemoveMute(ctx context.Context, owner kernel.OwnerID, id string) error {
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if _, err := r.GetMute(ctx, owner, id); err != nil {
			return ownerNotFound(err, "mute", id)
		}
		if err := r.DeleteMute(ctx, owner, id); err != nil {
			return err
		}
		return rec.add(ctx, s.event(owner, eventlogdomain.EventAccessChanged, "", id, now))
	})
}
