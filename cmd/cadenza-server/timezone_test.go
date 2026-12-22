package main

import (
	"os"
	"os/exec"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
)

// The server carries its own time zone database, so quiet hours take the
// zone a browser reports on a host with no zone files or only the new names.
func TestQuietHoursKnowEveryBrowserTimeZoneWithoutHostFiles(t *testing.T) {
	if os.Getenv("CADENZA_TEST_ZONES") == "" {
		// Go reads GOROOT when the program starts, so the check runs in a
		// copy of this test that finds no Go toolchain to borrow zones from.
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$") //nolint:gosec // this test binary
		cmd.Env = append(os.Environ(), "CADENZA_TEST_ZONES=1", "GOROOT="+t.TempDir(), "ZONEINFO="+t.TempDir())
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	for _, zone := range []string{"Asia/Saigon", "Asia/Calcutta", "Asia/Ho_Chi_Minh", "Asia/Kolkata",
		"Europe/Kiev", "America/Buenos_Aires", "Europe/Berlin", "UTC"} {
		p := notifydomain.DefaultPreferences()
		p.Quiet.On, p.Quiet.TimeZone = true, zone
		if _, err := notifydomain.NewSettings(p); err != nil {
			t.Errorf("%s: %v", zone, err)
		}
	}
	p := notifydomain.DefaultPreferences()
	p.Quiet.On, p.Quiet.TimeZone = true, "Asia/Nowhere"
	if _, err := notifydomain.NewSettings(p); err == nil {
		t.Error("a made-up zone was accepted")
	}
}
