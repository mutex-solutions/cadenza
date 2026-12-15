package notify_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/notify"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestDefaultSettingsNotifyEverythingWithPrivateTitles(t *testing.T) {
	d := notify.DefaultSettings()
	if !d.PrivateTitles || d.Quiet.On || !d.Question || !d.Review || !d.Request || !d.Publish {
		t.Fatalf("defaults %+v", d)
	}
	set, err := notify.NewSettings(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range spec.NotifyKinds {
		if !set.Wants(k) {
			t.Fatalf("%s is on by default", k)
		}
	}
}

func TestKindsWithoutASwitchAlwaysNotify(t *testing.T) {
	set, _ := notify.NewSettings(spec.NotificationSettings{Quiet: notify.DefaultSettings().Quiet})
	for _, k := range []string{spec.NotifyQuestion, spec.NotifyReview, spec.NotifyRequest, spec.NotifyPublish} {
		if set.Wants(k) {
			t.Fatalf("%s is off", k)
		}
	}
	for _, k := range []string{spec.NotifyShared, spec.NotifyDevice, spec.NotifySummary, spec.NotifyTest} {
		if !set.Wants(k) {
			t.Fatalf("%s has no switch and always notifies", k)
		}
	}
}

func TestSettingsValidation(t *testing.T) {
	bad := []spec.QuietHours{
		{On: true, Start: "22:00", End: "22:00"},
		{Start: "24:00", End: "07:00"},
		{Start: "7:00", End: "08:00"},
		{Start: "22:00", End: "07:60"},
		{Start: "22:00", End: "07:00", TimeZone: "Mars/Olympus"},
		{Start: "22:00", End: "07:00", TimeZone: "../../etc/passwd"},
		{Start: "22:00", End: "07:00", TimeZone: "Local"},
	}
	for _, q := range bad {
		if _, err := notify.NewSettings(spec.NotificationSettings{Quiet: q}); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%+v accepted: %v", q, err)
		}
	}
	set, err := notify.NewSettings(spec.NotificationSettings{Quiet: spec.QuietHours{Start: "22:00", End: "07:00"}})
	if err != nil || set.Quiet.TimeZone != "UTC" {
		t.Fatalf("an empty time zone is UTC: %+v %v", set.Quiet, err)
	}
}

func at(h, m int) time.Time { return time.Date(2026, 12, 15, h, m, 0, 0, time.UTC) }

func TestQuietHoursAcrossMidnight(t *testing.T) {
	set, err := notify.NewSettings(spec.NotificationSettings{Quiet: spec.QuietHours{On: true, Start: "22:00", End: "07:00"}})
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
	set, _ := notify.NewSettings(spec.NotificationSettings{Quiet: spec.QuietHours{On: true, Start: "13:00", End: "14:00", TimeZone: "Asia/Ho_Chi_Minh"}})
	// 13:30 in Ho Chi Minh City (UTC+7) is 06:30 UTC.
	if !set.QuietAt(at(6, 30)) || set.QuietAt(at(13, 30)) || set.QuietAt(at(7, 0)) {
		t.Fatal("quiet hours follow the owner's time zone")
	}
	off, _ := notify.NewSettings(spec.NotificationSettings{Quiet: spec.QuietHours{Start: "00:00", End: "23:59"}})
	if off.QuietAt(at(12, 0)) {
		t.Fatal("quiet hours that are off are never quiet")
	}
}
