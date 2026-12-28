package notifydomain_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestDefaultsNotifyEverythingAndShowWhoAndWhere(t *testing.T) {
	d := notifydomain.DefaultPreferences()
	if !d.PrivateTitles || d.Shows != notifydomain.ShowsWho || d.Quiet.On || !d.Question || !d.Review || !d.Request || !d.Publish {
		t.Fatalf("defaults %+v", d)
	}
	set, err := notifydomain.NewSettings(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range notifydomain.Kinds {
		if !set.Wants(k) {
			t.Fatalf("%s is on by default", k)
		}
	}
}

func TestKindsWithoutASwitchAlwaysNotify(t *testing.T) {
	set, _ := notifydomain.NewSettings(notifydomain.Preferences{Quiet: notifydomain.DefaultPreferences().Quiet})
	for _, k := range []string{notifydomain.KindQuestion, notifydomain.KindReview, notifydomain.KindRequest, notifydomain.KindPublish} {
		if set.Wants(k) {
			t.Fatalf("%s is off", k)
		}
	}
	for _, k := range []string{notifydomain.KindShared, notifydomain.KindTakedown, notifydomain.KindDevice, notifydomain.KindSummary, notifydomain.KindTest} {
		if !set.Wants(k) {
			t.Fatalf("%s has no switch and always notifies", k)
		}
	}
}

func TestSettingsValidation(t *testing.T) {
	bad := []notifydomain.QuietHours{
		{On: true, Start: "22:00", End: "22:00"},
		{Start: "24:00", End: "07:00"},
		{Start: "7:00", End: "08:00"},
		{Start: "22-00", End: "08:00"},
		{Start: "22:00", End: "07:60"},
		{Start: "22:00", End: "07:00", TimeZone: "Mars/Olympus"},
		{Start: "22:00", End: "07:00", TimeZone: "../../etc/passwd"},
		{Start: "22:00", End: "07:00", TimeZone: "Local"},
	}
	for _, q := range bad {
		if _, err := notifydomain.NewSettings(notifydomain.Preferences{Quiet: q}); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%+v accepted: %v", q, err)
		}
	}
	set, err := notifydomain.NewSettings(notifydomain.Preferences{Quiet: notifydomain.QuietHours{Start: "22:00", End: "07:00"}})
	if err != nil || set.Quiet.TimeZone != "UTC" {
		t.Fatalf("an empty time zone is UTC: %+v %v", set.Quiet, err)
	}
}

func at(h, m int) time.Time { return time.Date(2026, 12, 15, h, m, 0, 0, time.UTC) }

func TestQuietHoursAcrossMidnight(t *testing.T) {
	set, err := notifydomain.NewSettings(notifydomain.Preferences{Quiet: notifydomain.QuietHours{On: true, Start: "22:00", End: "07:00"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		t     time.Time
		quiet bool
	}{{at(21, 59), false}, {at(22, 0), true}, {at(23, 30), true}, {at(0, 0), true}, {at(6, 59), true}, {at(7, 0), false}, {at(12, 0), false}} {
		if got := set.QuietAt(c.t); got != c.quiet {
			t.Errorf("%s: quiet %v, want %v", c.t.Format("15:04"), got, c.quiet)
		}
	}
}

func TestQuietHoursWithinADayAndInTheOwnersZone(t *testing.T) {
	set, _ := notifydomain.NewSettings(notifydomain.Preferences{Quiet: notifydomain.QuietHours{On: true, Start: "13:00", End: "14:00", TimeZone: "Asia/Ho_Chi_Minh"}})
	// 13:30 in Ho Chi Minh City (UTC+7) is 06:30 UTC.
	if !set.QuietAt(at(6, 30)) || set.QuietAt(at(13, 30)) || set.QuietAt(at(7, 0)) {
		t.Fatal("quiet hours follow the owner's time zone")
	}
	off, _ := notifydomain.NewSettings(notifydomain.Preferences{Quiet: notifydomain.QuietHours{Start: "00:00", End: "23:59"}})
	if off.QuietAt(at(12, 0)) {
		t.Fatal("quiet hours that are off are never quiet")
	}
}

// An app that knows only private titles, one that knows both and one that
// sends back what it doesn't understand all get what they meant.
func TestWhatShowsAndPrivateTitlesAgree(t *testing.T) {
	const nothing, who, everything = notifydomain.ShowsNothing, notifydomain.ShowsWho, notifydomain.ShowsEverything
	on, off := true, false
	is := func(v string) *string { return &v }
	for name, c := range map[string]struct {
		now     string
		shows   *string
		private *bool
		want    string
	}{
		"an old app turns it off":                 {nothing, nil, &off, everything},
		"an old app turns it on":                  {everything, nil, &on, nothing},
		"an old app says again what it sees":      {who, nil, &on, who},
		"an old app turns it off over who":        {who, nil, &off, everything},
		"sent back unchanged with it off":         {nothing, is(nothing), &off, everything},
		"sent back unchanged with it on":          {everything, is(everything), &on, nothing},
		"a new app chooses who":                   {nothing, is(who), nil, who},
		"a new app chooses who and says both":     {everything, is(who), &on, who},
		"a new app chooses nothing and says both": {who, is(nothing), &on, nothing},
		"a new app chooses everything":            {who, is(everything), nil, everything},
		"a stale copy sent back with it on":       {nothing, is(everything), &on, nothing},
		"something else changes":                  {who, nil, nil, who},
	} {
		now := notifydomain.DefaultPreferences().With(notifydomain.PreferencesChange{Shows: &c.now})
		got := now.With(notifydomain.PreferencesChange{Shows: c.shows, PrivateTitles: c.private})
		if got.Shows != c.want || got.PrivateTitles != (c.want != everything) {
			t.Errorf("%s: shows %q, private titles %v, want %q", name, got.Shows, got.PrivateTitles, c.want)
		}
		if c.private == nil {
			continue
		}
		all := now
		all.Shows, all.PrivateTitles = "", *c.private
		if c.shows != nil {
			all.Shows = *c.shows
		}
		if got := all.Replacing(now); got.Shows != c.want || got.PrivateTitles != (c.want != everything) {
			t.Errorf("%s, all at once: shows %q, private titles %v, want %q", name, got.Shows, got.PrivateTitles, c.want)
		}
	}
	bad := notifydomain.DefaultPreferences()
	bad.Shows = "titles"
	if _, err := notifydomain.NewSettings(bad); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("an unknown choice is accepted: %v", err)
	}
	if got := bad.Stored(); got.Shows != nothing {
		t.Errorf("one a newer server stored reads as %q", got.Shows)
	}
	bad.Shows = ""
	if got := bad.Stored(); got.Shows != who {
		t.Errorf("private titles on from an older server read as %q", got.Shows)
	}
	bad.PrivateTitles = false
	if got := bad.Stored(); got.Shows != everything {
		t.Errorf("private titles off from an older server read as %q", got.Shows)
	}
}

// Settings that say what they show are stored without a look at the old ones,
// so what was stored may make no difference to them.
func TestSettingsThatSayWhatTheyShowNeedNoOldOnes(t *testing.T) {
	stored := []notifydomain.Preferences{}
	for _, shows := range []string{notifydomain.ShowsNothing, notifydomain.ShowsWho, notifydomain.ShowsEverything} {
		stored = append(stored, notifydomain.Preferences{Shows: shows, PrivateTitles: shows != notifydomain.ShowsEverything})
	}
	for _, shows := range []string{"", notifydomain.ShowsNothing, notifydomain.ShowsWho, notifydomain.ShowsEverything} {
		for _, private := range []bool{true, false} {
			in := notifydomain.Preferences{Shows: shows, PrivateTitles: private}
			if shows != "" && private == (shows != notifydomain.ShowsEverything) != in.SaysWhatItShows() {
				t.Errorf("%+v says what it shows: %v", in, in.SaysWhatItShows())
			}
			for _, now := range stored {
				if in.SaysWhatItShows() && in.Replacing(now) != in {
					t.Errorf("%+v in place of %+v became %+v", in, now, in.Replacing(now))
				}
			}
		}
	}
	if (notifydomain.Preferences{PrivateTitles: true}).SaysWhatItShows() {
		t.Error("an older app doesn't say what notifications show")
	}
}
