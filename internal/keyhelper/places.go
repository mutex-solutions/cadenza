package keyhelper

import (
	"path"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// The program's subcommands.
const (
	CommandServe   = "serve"   // answers the control socket
	CommandRecheck = "recheck" // root's job: can agents here become an administrator?
	CommandAllow   = "allow"   // allow <user>: whose programs may ask
	CommandReset   = "reset"   // forgets the server it belongs to
	CommandRemove  = "remove"  // removes the helper from this computer
	CommandWords   = "words"   // the words to compare when pairing
)

// Files in Places.State, and their modes.
const (
	IdentityFile = "identity.key" // the helper's private key
	AdminFile    = "admin.json"   // the strongest warning so far; none yet when it is missing
	PairingFile  = "pairing.json" // the server it belongs to

	PrivateMode = 0o600 // IdentityFile and AdminFile
	PublicMode  = 0o644 // PairingFile
)

// Places are the paths and names on one system that more than one part uses.
type Places struct {
	State    string // the helper's folder
	Allowed  string // names the one user whose programs may ask; root's file
	Socket   string // the control socket
	Asked    string // the helper asks for a recheck by writing a file here
	Answered string // root's job answers here; the helper can only read
	// Service, SocketUnit and RecheckUnit are the service manager's names.
	// SocketUnit is empty where the service holds its own socket.
	Service, SocketUnit, RecheckUnit string
}

// PlacesOn are the places on a system, by its runtime.GOOS name; false for a
// system the helper doesn't run on.
func PlacesOn(system string) (Places, bool) {
	run := func(p Places) (Places, bool) {
		p.Socket = keywire.SocketPath(system) // the CLI needs it too
		dir := path.Dir(p.Socket)
		p.Asked = path.Join(dir, "recheck.d")
		p.Answered = path.Join(dir, "checked.d")
		return p, true
	}
	switch system {
	case "linux":
		return run(Places{
			State: "/var/lib/cadenza-keyhelper", Allowed: "/etc/cadenza-keyhelper/allowed-user",
			Service: "cadenza-keyhelper.service", SocketUnit: "cadenza-keyhelper.socket", RecheckUnit: "cadenza-keyhelper-recheck.service",
		})
	case "darwin":
		return run(Places{
			State: "/var/db/cadenza-keyhelper", Allowed: "/etc/cadenza-keyhelper/allowed-user",
			Service: "solutions.mutex.cadenza-keyhelper", RecheckUnit: "solutions.mutex.cadenza-keyhelper-recheck",
		})
	}
	return Places{}, false
}
