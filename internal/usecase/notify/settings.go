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

// SaveSettings checks and stores all of the owner's notification settings.
func (s *Service) SaveSettings(ctx context.Context, owner kernel.OwnerID, in notifydomain.Preferences) (notifydomain.Preferences, error) {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	// Refused here, a save costs no read of what is stored.
	if _, err := notifydomain.NewSettings(in.Replacing(notifydomain.DefaultPreferences())); err != nil {
		return notifydomain.Preferences{}, err
	}
	now, err := s.settings(ctx, owner)
	if err != nil {
		return notifydomain.Preferences{}, err
	}
	return s.saveSettings(ctx, owner, in.Replacing(now.Preferences))
}

// ChangeSettings changes only the settings c names, so two devices changing
// different ones at the same moment both get their way. A choice to show more
// made before somebody else's choice is refused with ReasonStale; then it
// returns the settings as they are, and none of c is saved.
func (s *Service) ChangeSettings(ctx context.Context, owner kernel.OwnerID, c notifydomain.PreferencesChange) (notifydomain.Preferences, error) {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	now, err := s.settings(ctx, owner)
	if err != nil {
		return notifydomain.Preferences{}, err
	}
	if now.TooLate(c) {
		return now.Preferences, kernel.Conflict("what notifications show was changed meanwhile").WithReason(kernel.ReasonStale).
			WithFix("look at the settings again, then choose")
	}
	return s.saveSettings(ctx, owner, now.With(c))
}

func (s *Service) saveSettings(ctx context.Context, owner kernel.OwnerID, in notifydomain.Preferences) (notifydomain.Preferences, error) {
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

func (s *Service) settings(ctx context.Context, owner kernel.OwnerID) (notifydomain.Settings, error) {
	p := notifydomain.DefaultPreferences()
	raw, err := s.repo.GetNotifySettings(ctx, owner)
	switch {
	case kernel.Is(err, kernel.KindNotFound):
	case err != nil:
		return notifydomain.Settings{}, err
	default:
		p.Shows = "" // not the default: an older server saved none
		if err := json.Unmarshal(raw, &p); err != nil {
			return notifydomain.Settings{}, kernel.Internal(err, "read notification settings")
		}
		p = p.Stored()
	}
	return notifydomain.NewSettings(p)
}
