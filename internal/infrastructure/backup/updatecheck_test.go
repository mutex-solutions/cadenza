package backup_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// asked records the ids of the update check's requests.
type asked struct{ ids []string }

func (a *asked) Ask(_ context.Context, id, _ string) (string, string) {
	a.ids = append(a.ids, id)
	return "ok", ""
}
func (a *asked) Request(id, _ string) []string { return []string{id} }

type settingsStore interface {
	stores
	Account() account.Store
	Settings() sqlstore.Settings
}

// lookOnce starts a server's update check on st at the time of clock and
// ends it after its first look. It returns what admins then see.
func lookOnce(t *testing.T, st settingsStore, clock kernel.Clock, u account.Updates) account.UpdateCheck {
	t.Helper()
	s := account.NewService(account.Deps{Store: st.Account(), Settings: st.Settings(), Clock: clock, Updates: u,
		Config: account.Config{UpdateCheck: account.UpdateCheckOn}})
	looked, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.RunUpdateCheck(looked, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()
	// The status waits for the database, which the look holds first or after:
	// ask until the look has stored its schedule or sent its request.
	for {
		out, err := s.UpdateCheck(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if out.State != account.UpdateCheckOn || out.FirstAt > 0 || (out.LastAt > 0 && out.LastResult != "") {
			stop()
			<-done
			return out
		}
	}
}

// overdue are schedules whose request is long due, and the switch.
var overdue = map[string]struct {
	schedule string
	off      bool
}{
	"never sent":     {`{"armed_at":1,"ran_ms":86400000,"seen_at":2}`, false},
	"sent before":    {`{"armed_at":1,"next_at":2,"sender":"uc_other"}`, false},
	"sent, then off": {`{"armed_at":1,"next_at":2}`, true},
}

// A restored server waits a whole day of its own before it asks, however long
// the request of the backup's server is due, and keeps the id and an off.
func TestARestoredServerWaitsADayForItsUpdateCheck(t *testing.T) {
	for _, eng := range engines() {
		for name, c := range overdue {
			t.Run(eng.name+" "+name, func(t *testing.T) {
				src, dst := eng.fresh(t), eng.fresh(t)
				st := eng.open(t, src).(settingsStore)
				set := st.Settings()
				err := errors.Join(set.SetSetting(ctx, "update_check", `{"id":"the-id"}`), set.SetSetting(ctx, sqlstore.UpdateCheckSchedule, c.schedule))
				if c.off {
					err = errors.Join(err, set.SetSetting(ctx, "update_check_off", "1"))
				}
				out := filepath.Join(t.TempDir(), "cadenza.backup.tar.gz")
				if _, cerr := backup.Create(ctx, src, out, "0.9.0"); errors.Join(err, cerr, st.Close()) != nil {
					t.Fatal(err, cerr)
				}
				if _, err := backup.Restore(ctx, dst, out, false); err != nil {
					t.Fatal(err)
				}
				restored := eng.open(t, dst).(settingsStore)
				defer restored.Close()
				if v, err := restored.Settings().GetSetting(ctx, sqlstore.UpdateCheckSchedule); !kernel.Is(err, kernel.KindNotFound) {
					t.Errorf("the restored schedule: %q %v", v, err)
				}
				u, clock := &asked{}, kernel.NewFakeClock(testkit.Start)
				st2 := lookOnce(t, restored, clock, u)
				want := account.UpdateCheck{State: account.UpdateCheckOn, Request: []string{"the-id"}, FirstAt: clock.Now().Add(24 * time.Hour).UnixMilli()}
				if c.off {
					want.State, want.FirstAt = account.UpdateCheckOff, 0
				}
				if len(u.ids) != 0 || st2.State != want.State || st2.FirstAt != want.FirstAt || st2.Request[0] != "the-id" {
					t.Errorf("%d requests, %+v, want %+v", len(u.ids), st2, want)
				}
			})
		}
	}
}
