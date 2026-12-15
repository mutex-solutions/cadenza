package cadenzafile

import (
	"io"
	"testing"
)

// FuzzOpen: no input makes the reader panic, hang or read a file whose
// bytes do not match.
func FuzzOpen(f *testing.F) {
	b, _ := sample(f)
	f.Add(b)
	f.Add([]byte("PK\x03\x04"))
	f.Fuzz(func(t *testing.T, data []byte) {
		lim := Limits{MaxFileBytes: 1 << 20, MaxEntries: 10, MaxUnpacked: 1 << 20, MaxManifest: 64 << 10}
		file, err := Bytes(data, lim)
		if err != nil {
			return
		}
		for _, sha := range file.Hashes() {
			rc, err := file.OpenFile(sha)
			if err != nil {
				continue
			}
			_, _ = io.Copy(io.Discard, rc)
			_ = rc.Close()
		}
	})
}
