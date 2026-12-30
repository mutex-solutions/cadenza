package caller

import (
	"net"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
)

// Tree is unused on macOS.
type Tree struct{}

// Asking keeps no process reference on macOS.
func Asking(*net.UnixConn) (Tree, bool) { return Tree{}, true }

// Close has nothing to release on macOS.
func (Tree) Close() {}

// Room lets every caller through: macOS tells nobody, except in ways it keeps
// to itself, whether another program is in a sandbox. The help says so.
func (Tree) Room(*net.UnixConn) (*launch.Room, bool) { return nil, true }
