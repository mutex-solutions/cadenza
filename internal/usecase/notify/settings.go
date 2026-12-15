package notify

import (
	"context"
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Settings returns the owner's notification settings, or the defaults.
func (s *Service) Settings(ctx context.Context, owner kernel.OwnerID) (notifydomain.Preferences, error) {
	set, err := s.settings(ctx, owner)
	return set.Preferences, err
}

// SaveSettings checks and stores the owner's notification settings.
func (s *Service) SaveSettings(ctx context.Context, owner kernel.OwnerID, in notifydomain.Preferences) (notifydomain.Preferences, error) {
	set, err := notifydomain.NewSettings(in)
	if err != nil {
		return notifydomain.Preferences{}, err
	}
	raw, err := json.Marshal(set.Preferences)
	if err != nil {
		return notifydomain.Preferences{}, kernel.Internal(err, "encode notification settings")
	}
	return set.Preferences, s.repo.SaveNotifySettings(ctx, owner, raw, s.clock.Now())
}

// settings reads the owner's stored settings over the defaults.
func (s *Service) settings(ctx context.Context, owner kernel.OwnerID) (notifydomain.Settings, error) {
	p := notifydomain.DefaultPreferences()
	raw, err := s.repo.GetNotifySettings(ctx, owner)
	switch {
	case kernel.Is(err, kernel.KindNotFound):
	case err != nil:
		return notifydomain.Settings{}, err
	default:
		if err := json.Unmarshal(raw, &p); err != nil {
			return notifydomain.Settings{}, kernel.Internal(err, "read notification settings")
		}
	}
	return notifydomain.NewSettings(p)
}
