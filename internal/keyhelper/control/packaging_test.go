package control

import (
	"encoding/xml"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

const packaging = "../../../packaging/keyhelper/"

func places(t *testing.T, system string) keyhelper.Places {
	t.Helper()
	p, ok := keyhelper.PlacesOn(system)
	if !ok {
		t.Fatalf("no places on %s", system)
	}
	return p
}

// settings are the lines of a systemd unit that are no comment.
func settings(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile(packaging + "linux/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(strings.Split(string(b), "\n"), func(s string) bool { return s == "" || s[0] == '#' })
}

func TestSystemdUnits(t *testing.T) {
	p := places(t, "linux")
	base := func(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }
	socket, service := settings(t, p.SocketUnit), settings(t, p.Service)
	for _, c := range []struct {
		unit []string
		name string
		want []string
	}{
		{socket, p.SocketUnit, []string{
			"[Unit]", "Description=Control socket of the Cadenza key helper", "[Socket]", "[Install]",
			"ConditionPathExists=" + p.Allowed, "ListenStream=" + p.Socket, "SocketMode=0600", "DirectoryMode=0755", "RemoveOnStop=yes", "WantedBy=sockets.target",
		}},
		{service, p.Service, []string{
			"[Unit]", "Description=Cadenza key helper", "After=" + p.SocketUnit, "[Service]", "Type=exec", "Restart=on-failure", "[Install]", "Also=" + p.SocketUnit,
			"SystemCallFilter=~bind listen", "SystemCallFilter=~io_uring_setup", "SystemCallErrorNumber=EPERM",
			"Requires=" + p.SocketUnit, "ExecStart=/usr/bin/cadenza-keyhelper " + keyhelper.CommandServe,
			"User=cadenza-keyhelper", "Group=cadenza-keyhelper", "UMask=0022", "TimeoutStopSec=10",
			"StateDirectory=" + base(p.State), "StateDirectoryMode=0755",
			"RuntimeDirectory=" + strings.TrimPrefix(p.Asked, "/run/"), "RuntimeDirectoryMode=0700",
			"LimitCORE=0", "MemorySwapMax=0", "SocketBindDeny=any", "NoNewPrivileges=yes", "CapabilityBoundingSet=", "ProtectSystem=strict",
			"ProtectHome=yes", "ProtectProc=invisible", "PrivateDevices=yes", "PrivateTmp=yes", "RestrictSUIDSGID=yes", "SystemCallFilter=@system-service",
			"RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6", "ProtectClock=yes", "ProtectControlGroups=yes", "ProtectHostname=yes", "ProtectKernelLogs=yes",
			"ProtectKernelModules=yes", "ProtectKernelTunables=yes", "LockPersonality=yes", "MemoryDenyWriteExecute=yes", "RestrictNamespaces=yes",
			"RestrictRealtime=yes", "SystemCallArchitectures=native",
		}},
	} {
		for _, line := range c.want {
			if !slices.Contains(c.unit, line) {
				t.Errorf("%s: no line %s", c.name, line)
			}
		}
		left := slices.Clone(c.want)
		for _, line := range c.unit { // a later line can undo one above it
			i := slices.Index(left, line)
			if i < 0 {
				t.Errorf("%s: %s is there and nothing asks for it", c.name, line)
				continue
			}
			left = slices.Delete(left, i, i+1)
		}
	}
	for _, line := range slices.Concat(socket, service) {
		name, _, _ := strings.Cut(line, "=")
		switch name {
		case "SocketUser", "SocketGroup", "Accept": // the user is written in later, by root
			t.Errorf("the socket ships with %s", line)
		case "PrivateUsers", "DynamicUser": // no real users to see; no words to read
			t.Errorf("the service ships with %s", line)
		case "ReadWritePaths", "AmbientCapabilities", "Environment", "EnvironmentFile":
			t.Errorf("the service may do more than it needs: %s", line)
		}
	}
	if user := settings(t, "cadenza-keyhelper.sysusers.conf"); len(user) != 1 || !strings.HasPrefix(user[0], "u cadenza-keyhelper - ") {
		t.Errorf("the account: %q", user)
	}
}

// "allow" is the first thing after the installation, and refuses a computer
// without the helper's folder. systemd would make it only when the service
// starts, which is later.
func TestTheInstallationMakesTheHelpersFolder(t *testing.T) {
	p := places(t, "linux")
	want := "d " + p.State + " 0755 cadenza-keyhelper cadenza-keyhelper -"
	if folder := settings(t, "cadenza-keyhelper.tmpfiles.conf"); len(folder) != 1 || folder[0] != want {
		t.Errorf("the folder: %q, want %q", folder, want)
	}
}

// plist is a property list, or one of its values.
type plist struct {
	XMLName xml.Name
	Text    string  `xml:",chardata"`
	In      []plist `xml:",any"`
}

// flat writes every value under the names above it.
func (p plist) flat(at string, out map[string]string) {
	if p.XMLName.Local != "dict" {
		value := strings.TrimSpace(p.Text)
		if value == "" {
			value = p.XMLName.Local
		}
		for _, x := range p.In {
			value += " " + x.Text
		}
		out[at] = value
		return
	}
	for i := 0; i+1 < len(p.In); i += 2 {
		p.In[i+1].flat(at+"/"+p.In[i].Text, out)
	}
}

func TestLaunchdFile(t *testing.T) {
	p := places(t, "darwin")
	b, err := os.ReadFile(packaging + "macos/" + p.Service + ".plist")
	if err != nil {
		t.Fatal(err)
	}
	var list plist
	if err := xml.Unmarshal(b, &list); err != nil || len(list.In) != 1 {
		t.Fatalf("%v: %+v", err, list)
	}
	got := map[string]string{}
	list.In[0].flat("", got)
	want := map[string]string{
		"/Label": p.Service, "/ProgramArguments": "array /Library/PrivilegedHelperTools/cadenza-keyhelper " + keyhelper.CommandServe,
		"/UserName": "_cadenza-keyhelper", "/GroupName": "_cadenza-keyhelper", "/Umask": "18", "/ExitTimeOut": "10",
		"/Sockets/Control/SockPathName": p.Socket, "/Sockets/Control/SockPathMode": "384", "/inetdCompatibility/Wait": "true",
		"/HardResourceLimits/Core": "0", "/SoftResourceLimits/Core": "0",
	}
	for name, value := range want {
		if got[name] != value {
			t.Errorf("%s is %q, want %q", name, got[name], value)
		}
	}
	for name, value := range got { // so no owner of the socket and no other socket either
		if _, known := want[name]; !known {
			t.Errorf("%s is %q and nothing asks for it", name, value)
		}
	}
}
