//go:build linux || darwin

package cli

import (
	"net"
	"os"
	"path/filepath"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/memory"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/sleepclock"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// What a helper looks at before it asks anybody: whether it could keep a key.

// unready is why this helper couldn't stay with a key, "" if it can. A sandbox
// may keep the clock from it, or the socket of a key for a time, and once the
// person has answered it is too late to hear of that. The memory comes last: see room.
func (h *keeper) unready(forTime, unlocked bool) string {
	if h.clock.Awake() == sleepclock.Unreadable {
		return keyNoClock
	}
	if forTime && !reachable(filepath.Join(filepath.Dir(h.path), keyHash(h.path, "try"))) {
		return keyNoSocket
	}
	if !h.room(unlocked) {
		return keyUnlocked
	}
	return ""
}

// reachable tries a socket at path, which is nobody else's, and removes it.
func reachable(path string) bool {
	_ = os.Remove(path)
	l, e := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if e != nil {
		return false
	}
	defer l.Close()
	c, e := keyDial(path)
	if e != nil {
		return false
	}
	_ = c.Close()
	return true
}

// Whether swap keeps what it holds unreadable. Tests decide it themselves.
var swapIsSafe = memory.SwapIsSafe

const (
	unlockedSafe = "This computer doesn't lock memory for keys. Its swap is encrypted or off, so nothing readable reaches the disk."
	unlockedSwap = "This computer doesn't lock memory for keys. They may reach the disk in its swap."
	profileGoes  = "cadenza removes this browser's profile once the browser has ended, if that is within a day."
	profileStays = "cadenza doesn't remove this browser's profile, and what is filled may stay in its files. Start the browser with the folder that cadenza key browser prints, and give --fill that folder."
	// keyUnlocked refuses before anybody is asked.
	keyUnlocked = "unlocked"
	keyNoTree   = "no_tree"
	// As keyUnlocked: see unready.
	keyNoClock  = "no_clock"
	keyNoSocket = "no_socket"
)

// room takes the memory for the values before anybody is asked for one. Where
// it can't be locked, the caller hears so first, and it goes on only if the
// swap is no risk or the caller accepts it. Both are signed as they are: the
// card says something only where both are against the person.
func (h *keeper) room(accepted bool) bool {
	h.plan.Swap, h.plan.Unlocked = false, false
	if h.plan.IsPasskey() || len(h.plan.Fields) > w.MaxFields {
		return true // nothing is given, or nobody is asked
	}
	h.buffers.allocate(len(h.plan.Fields))
	locked := len(h.buffers.locked) == len(h.plan.Fields)
	h.plan.Swap, h.plan.Unlocked = !swapIsSafe(), !locked
	switch {
	case locked:
	case !h.plan.Swap:
		h.notes = append(h.notes, unlockedSafe)
	case accepted:
		h.notes = append(h.notes, unlockedSwap)
	default:
		return false
	}
	return true
}
