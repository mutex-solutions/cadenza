package httpapi_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Notification settings start with who and where, round-trip over
// HTTP, and refuse quiet hours that start and end at the same time.
func TestNotificationSettingsOverHTTP(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	var got spec.NotificationSettings
	h.mustCall(t, "GET", "/api/v1/notifications/settings", owner, nil, &got)
	if got.Shows != notifydomain.ShowsWho || !got.PrivateTitles || !got.Question || got.Quiet.On {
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

// An app from before the choice sends all settings at once and knows only
// private titles: what it doesn't touch stays, and its switch still works.
func TestAnOlderAppSavesNotificationSettings(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	type old struct {
		Question      bool            `json:"question"`
		Review        bool            `json:"review"`
		Request       bool            `json:"request"`
		Publish       bool            `json:"publish"`
		PrivateTitles bool            `json:"private_titles"`
		Quiet         spec.QuietHours `json:"quiet"`
	}
	for _, c := range []struct {
		change func(*old)
		want   string
	}{
		{func(s *old) { s.Publish = false }, notifydomain.ShowsWho},
		{func(s *old) { s.PrivateTitles = false }, notifydomain.ShowsEverything},
		{func(s *old) { s.PrivateTitles = true }, notifydomain.ShowsNothing},
		{func(s *old) { s.Publish = true }, notifydomain.ShowsNothing},
	} {
		var sees old
		h.mustCall(t, "GET", "/api/v1/notifications/settings", owner, nil, &sees)
		c.change(&sees)
		var saved spec.NotificationSettings
		h.mustCall(t, "POST", "/api/v1/notifications/settings", owner, sees, &saved)
		if saved.Shows != c.want || saved.PrivateTitles != sees.PrivateTitles || saved.Publish != sees.Publish {
			t.Errorf("sent %+v, saved %+v, want it to show %q", sees, saved, c.want)
		}
	}
}

// A phone tells a source what needs the owner on its other sources; a count
// out of range is refused and another device's id is not found.
func TestDeviceBadgeOverHTTP(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	var dev spec.DeviceOutput
	h.mustCall(t, "POST", "/api/v1/devices", owner, spec.DeviceInput{Provider: "webpush", Token: []byte(`{"endpoint":"https://push.test/1"}`)}, &dev)
	h.mustCall(t, "POST", "/api/v1/devices/"+dev.DeviceID+"/badge", owner, spec.DeviceBadgeInput{Others: 4}, nil)
	if code, _ := h.call(t, "POST", "/api/v1/devices/"+dev.DeviceID+"/badge", owner, spec.DeviceBadgeInput{Others: -1}, nil); code != 400 {
		t.Fatalf("negative count: %d", code)
	}
	if code, _ := h.call(t, "POST", "/api/v1/devices/d_none/badge", owner, spec.DeviceBadgeInput{Others: 1}, nil); code != 404 {
		t.Fatalf("unknown device: %d", code)
	}
}

// A test no device received says what the owner can do about it: register
// the device again, whatever made its push service refuse it.
func TestNotificationTestWithNoDeviceSaysWhatToDo(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	code, e := h.call(t, "POST", "/api/v1/notifications/test", owner, nil, nil)
	if code != 503 || !strings.Contains(e.Fix, "turn notifications off and on, then send another test") {
		t.Fatalf("no device: %d %+v", code, e)
	}
	// Only the phone app shows what was tried, under this name.
	if !strings.Contains(e.Fix, "in the phone app, check Settings → Notifications → Delivery log") {
		t.Fatalf("where to see why: %q", e.Fix)
	}
}
