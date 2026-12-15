package cadenzafile

import "bytes"

// Bytes opens a .cadenza file held in memory.
func Bytes(b []byte, lim Limits) (*File, error) {
	return Open(bytes.NewReader(b), int64(len(b)), lim)
}
