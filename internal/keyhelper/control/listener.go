package control

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"runtime"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

// socketMode is what the service manager gives the socket: its owner, the
// allowed user, and nobody else.
const socketMode = 0o600

// Listener is the control socket the service manager made and handed over. The
// helper never makes one itself: only root can make it for another user.
func Listener() (net.Listener, error) {
	places, ok := keyhelper.PlacesOn(runtime.GOOS)
	if !ok {
		return nil, errors.New("the key helper doesn't run on this system")
	}
	f, err := handedOver()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return listenerOf(f, places.Socket)
}

// listenerOf takes f only if it is the unix socket at path and nobody but its
// owner can open it. A network socket is never taken.
func listenerOf(f *os.File, path string) (net.Listener, error) {
	l, err := net.FileListener(f)
	if err != nil {
		return nil, fmt.Errorf("the service manager handed over no listening socket: %w", err)
	}
	if err := isControlSocket(l, path); err != nil {
		_ = l.Close()
		return nil, err
	}
	return l, nil
}

func isControlSocket(l net.Listener, path string) error {
	if l.Addr().String() != path { // a network's address is no path either
		return fmt.Errorf("the service manager handed over another socket than %s", path)
	}
	at, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("the control socket: %w", err)
	}
	if at.Mode() != fs.ModeSocket|socketMode {
		return fmt.Errorf("%s has the mode %v, want a socket only its owner can open", path, at.Mode())
	}
	return nil
}
