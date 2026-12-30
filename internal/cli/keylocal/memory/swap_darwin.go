package memory

import (
	"encoding/binary"

	"golang.org/x/sys/unix"
)

// SwapIsSafe reports whether the system encrypts what it swaps to disk, as
// macOS does by itself. What it can't tell is not safe.
func SwapIsSafe() bool {
	b, err := unix.SysctlRaw("vm.swapusage")
	return err == nil && swapIsEncrypted(b)
}

// swapIsEncrypted reads struct xsw_usage: three sizes of eight bytes, the size
// of a page, and whether the swap is encrypted.
func swapIsEncrypted(usage []byte) bool {
	return len(usage) >= 32 && binary.NativeEndian.Uint32(usage[28:]) != 0
}
