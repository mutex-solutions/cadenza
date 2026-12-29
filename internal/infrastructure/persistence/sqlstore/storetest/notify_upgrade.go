package storetest

import (
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// testNotifyShowsUpgrade reads what a server before the choice of what
// notifications show left in the database, then changes another setting.
func testNotifyShowsUpgrade(t *testing.T, s Store) {
	svc := notify.NewService(notify.Deps{Repo: s.Notify(), Clock: kernel.NewFakeClock(t0), Log: slog.New(slog.DiscardHandler)})
	const rest = `"question":true,"review":true,"request":true,"publish":false,"quiet":{"on":true,"start":"22:00","end":"07:00","tz":"UTC"}`
	for stored, want := range map[string]string{
		"":                                      notifydomain.ShowsWho, // nothing was ever saved
		`{"private_titles":true,` + rest + `}`:  notifydomain.ShowsWho,
		`{"private_titles":false,` + rest + `}`: notifydomain.ShowsEverything,
		`{"shows":"nothing","private_titles":true,` + rest + `}`: notifydomain.ShowsNothing,
	} {
		who := kernel.OwnerID(kernel.NewID("o"))
		if stored != "" {
			must(t, s.Notify().SaveNotifySettings(ctx, who, json.RawMessage(stored), t0))
		}
		got, err := svc.Settings(ctx, who)
		must(t, err)
		if got.Shows != want {
			t.Errorf("stored %q shows %q, want %q", stored, got.Shows, want)
		}
		off := false
		_, err = svc.ChangeSettings(ctx, who, notifydomain.PreferencesChange{Review: &off})
		must(t, err)
		if got, err = svc.Settings(ctx, who); err != nil || got.Shows != want || got.Review {
			t.Errorf("stored %q, then another change: %+v, %v; want it to show %q", stored, got, err, want)
		}
		// What was stored before choices had a number counts as the first choice. An app takes a server
		// that names no number for an older one, and a late choice to show more would get through.
		first, nothing, everything := got.ShowsRev, notifydomain.ShowsNothing, notifydomain.ShowsEverything
		_, err = svc.ChangeSettings(ctx, who, notifydomain.PreferencesChange{Shows: &nothing, ShowsRev: &first})
		must(t, err)
		_, err = svc.ChangeSettings(ctx, who, notifydomain.PreferencesChange{Shows: &everything, ShowsRev: &first})
		if first != 1 || !kernel.HasReason(err, kernel.ReasonStale) {
			t.Errorf("stored %q: number %d, and a late choice to show more: %v; want 1 and a refusal", stored, first, err)
		}
	}
}
