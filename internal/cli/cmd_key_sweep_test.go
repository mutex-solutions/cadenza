//go:build linux || darwin

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFailedProfileSweepSaysSo(t *testing.T) {
	a, _, out, _ := newHelpApp(t)
	must(t, os.MkdirAll(a.ConfigDir, 0700))
	must(t, os.WriteFile(filepath.Join(a.ConfigDir, "browsers"), nil, 0600))
	a.sweepBrowsers(t.Context())
	if !strings.Contains(out.String(), "profile") {
		t.Error("no warning about the profile")
	}
	if !strings.Contains(keyHelp, "can copy files") {
		t.Error("no explanation of copies")
	}
	if profileOrPort("link/../folder", "/work") != "/work/link/../folder" {
		t.Error("cleaned before opening")
	}
}
