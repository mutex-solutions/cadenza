package accessdomain

import (
	"testing"
	"time"
)

func TestBrowserSessionRenewal(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	d := &Device{Kind: DeviceBrowser, CreatedAt: t0, LastUsedAt: t0, ExpiresAt: t0.Add(WebSessionTTL)}

	if _, ok := d.Renewal(t0.Add(10 * 24 * time.Hour)); ok {
		t.Fatal("renewed with more than half its life left")
	}
	now := t0.Add(20 * 24 * time.Hour)
	until, ok := d.Renewal(now)
	if !ok || !until.Equal(now.Add(WebSessionTTL)) {
		t.Fatalf("Renewal at day 20 = %v, %v; want %v", until, ok, now.Add(WebSessionTTL))
	}

	// The hard limit: never past WebSessionMaxAge from sign-in.
	d.ExpiresAt = t0.Add(WebSessionMaxAge - 5*24*time.Hour)
	now = t0.Add(WebSessionMaxAge - 10*24*time.Hour)
	until, ok = d.Renewal(now)
	if !ok || !until.Equal(t0.Add(WebSessionMaxAge)) {
		t.Fatalf("Renewal near the limit = %v, %v; want the limit", until, ok)
	}
	d.ExpiresAt = t0.Add(WebSessionMaxAge)
	if _, ok := d.Renewal(now); ok {
		t.Fatal("renewed past the hard limit")
	}
}

func TestRenewalSkipsAppsSSOAndEnded(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	now := t0.Add(20 * 24 * time.Hour)
	base := Device{Kind: DeviceBrowser, CreatedAt: t0, LastUsedAt: now, ExpiresAt: t0.Add(WebSessionTTL)}

	app := base
	app.Kind = DeviceApp
	sso := base
	sso.Idle = SSOIdle
	ended := base
	ended.EndedAt = &now
	expired := base
	expired.ExpiresAt = now
	for name, d := range map[string]*Device{"app": &app, "sso": &sso, "ended": &ended, "expired": &expired} {
		if _, ok := d.Renewal(now); ok {
			t.Errorf("%s device renewed", name)
		}
	}
}

func TestMachineIdle(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	m := &Machine{CreatedAt: t0}
	if m.Idle(t0.Add(MachineIdleTTL - time.Minute)) {
		t.Fatal("a never-seen machine is idle before 90 days from pairing")
	}
	if !m.Idle(t0.Add(MachineIdleTTL)) {
		t.Fatal("a never-seen machine is not idle 90 days after pairing")
	}
	m.LastSeenAt = t0.Add(60 * 24 * time.Hour)
	if m.Idle(t0.Add(MachineIdleTTL)) {
		t.Fatal("a machine seen 30 days ago is idle")
	}
	if !m.Idle(m.LastSeenAt.Add(MachineIdleTTL)) {
		t.Fatal("a machine unused for 90 days is not idle")
	}
}
