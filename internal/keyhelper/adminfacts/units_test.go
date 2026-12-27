package adminfacts

import (
	"os"
	"path"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

// Root starts the program by its full path. By its name alone systemd looks in
// /usr/local/bin before /usr/bin, and on many computers the person owns
// /usr/local: a program they put there would run as root.
func TestRecheckUnits(t *testing.T) {
	p, _ := keyhelper.PlacesOn("linux")
	dir := "../../../packaging/keyhelper/recheck/linux/"
	read := func(name string) string {
		t.Helper()
		body, err := os.ReadFile(path.Join(dir, name))
		must(t, err)
		return string(body)
	}
	service, asks := read(p.RecheckUnit), read(strings.TrimSuffix(p.RecheckUnit, ".service")+".path")
	for _, line := range []string{"ExecStart=/usr/bin/cadenza-keyhelper " + keyhelper.CommandRecheck, "StartLimitIntervalSec=0", "Before=" + p.Service, "Type=oneshot",
		"TimeoutStartSec=10", "UMask=0077", "NoNewPrivileges=yes", "ProtectSystem=full", "ProtectHome=read-only", "LimitCORE=0", "WantedBy=multi-user.target"} {
		if !strings.Contains(service, "\n"+line+"\n") {
			t.Errorf("%s: no line %q", p.RecheckUnit, line)
		}
	}
	for _, line := range []string{"DirectoryNotEmpty=" + p.Asked, "Unit=" + p.RecheckUnit, "StartLimitIntervalSec=0", "TriggerLimitIntervalSec=0", "WantedBy=multi-user.target"} {
		if !strings.Contains(asks, "\n"+line+"\n") {
			t.Errorf("the path unit: no line %q", line)
		}
	}
}

// The same on a Mac.
func TestRecheckPlist(t *testing.T) {
	p, _ := keyhelper.PlacesOn("darwin")
	body, err := os.ReadFile("../../../packaging/keyhelper/recheck/macos/" + p.RecheckUnit + ".plist")
	must(t, err)
	plist := strings.Join(strings.Fields(string(body)), "")
	for _, part := range []string{
		"<key>Label</key><string>" + p.RecheckUnit + "</string>",
		"<key>ProgramArguments</key><array><string>/Library/PrivilegedHelperTools/cadenza-keyhelper</string><string>" + keyhelper.CommandRecheck + "</string></array>",
		"<key>RunAtLoad</key><true/>",
		"<key>QueueDirectories</key><array><string>" + p.Asked + "</string></array>",
		"<key>ThrottleInterval</key><integer>0</integer>",
		"<key>Umask</key><integer>63</integer>", // 0077
		"<key>HardResourceLimits</key><dict><key>Core</key><integer>0</integer></dict>",
	} {
		if !strings.Contains(plist, part) {
			t.Errorf("no %s", part)
		}
	}
}

// Arch Linux ships this setting in its own /etc/sudoers. It lets nobody in
// without a password.
func TestSudoAsArchShipsIt(t *testing.T) {
	out := "Matching Defaults entries for dana on box:\n    secure_path=/usr/local/sbin\\:/usr/local/bin\\:/usr/bin\n\n" +
		"Runas and Command-specific defaults for dana:\n    Defaults!/usr/bin/visudo env_keep+=\"SUDO_EDITOR EDITOR VISUAL\"" +
		may + "    (ALL : ALL) ALL\n"
	if got := readSudo(dana, said{out: out}); got != no {
		t.Errorf("an administrator with a password: %s, want %s", got, no)
	}
}
