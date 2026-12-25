package notify

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// oneRowRepo keeps one owner's settings; afterRead runs once, between the
// first read and whatever is saved from it.
type oneRowRepo struct {
	notifydomain.Repo
	row       atomic.Pointer[json.RawMessage]
	afterRead func()
}

func (r *oneRowRepo) GetNotifySettings(context.Context, kernel.OwnerID) (json.RawMessage, error) {
	row := r.row.Load()
	if f := r.afterRead; f != nil {
		r.afterRead = nil
		f()
	}
	if row == nil {
		return nil, kernel.NotFound("no settings")
	}
	return *row, nil
}

func (r *oneRowRepo) SaveNotifySettings(_ context.Context, _ kernel.OwnerID, v json.RawMessage, _ time.Time) error {
	r.row.Store(&v)
	return nil
}

// Another device's change that arrives between reading and saving waits its
// turn; without that, it would be saved and then undone.
func TestTwoDevicesChangingSettingsAtOnceBothCount(t *testing.T) {
	r := &oneRowRepo{}
	s := NewService(Deps{Repo: r, Clock: kernel.NewFakeClock(time.Unix(0, 0))})
	off, other := false, make(chan error, 1)
	r.afterRead = func() {
		change := func() {
			_, err := s.ChangeSettings(t.Context(), "o_1", notifydomain.PreferencesChange{Publish: &off})
			other <- err
		}
		if s.settingsMu.TryLock() { // nobody has the turn: the other change slips in
			s.settingsMu.Unlock()
			change()
			return
		}
		go change()
	}
	if _, err := s.ChangeSettings(t.Context(), "o_1", notifydomain.PreferencesChange{Question: &off}); err != nil {
		t.Fatal(err)
	}
	if err := <-other; err != nil {
		t.Fatal(err)
	}
	got, err := s.Settings(t.Context(), "o_1")
	if err != nil || got.Question || got.Publish || !got.Review {
		t.Fatalf("settings = %+v, %v", got, err)
	}
}
