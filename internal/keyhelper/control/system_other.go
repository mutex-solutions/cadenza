//go:build !linux && !darwin

package control

import (
	"errors"
	"net"
	"os"
)

var errSystem = errors.New("the key helper doesn't run on this system")

func handedOver() (*os.File, error) { return nil, errSystem }

func peerUser(net.Conn) (uint32, error) { return 0, errSystem }
