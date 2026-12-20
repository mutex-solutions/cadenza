package httpapi_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Notification settings start with private titles on, round-trip over
// HTTP, and refuse quiet hours that start and end at the same time.
func TestNotificationSettingsOverHTTP(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	var got spec.NotificationSettings
	h.mustCall(t, "GET", "/api/v1/notifications/settings", owner, nil, &got)
	if !got.PrivateTitles || !got.Question || got.Quiet.On {
		t.Fatalf("defaults %+v", got)
	}
	got.Publish, got.Quiet = false, spec.QuietHours{On: true, Start: "22:00", End: "07:00", TimeZone: "Europe/Berlin"}
	var saved spec.NotificationSettings
	h.mustCall(t, "POST", "/api/v1/notifications/settings", owner, got, &saved)
	if saved != got {
		t.Fatalf("saved %+v, sent %+v", saved, got)
	}
	got.Quiet.End = "22:00"
	if code, _ := h.call(t, "POST", "/api/v1/notifications/settings", owner, got, nil); code != 400 {
		t.Fatalf("invalid quiet hours: %d", code)
	}
}
