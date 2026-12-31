//go:build !linux

package pace

// counter is there on Linux only: elsewhere work is measured by its time.
type counter struct{}

func openCounter() *counter { return nil }

func (*counter) read() int64    { return 0 }
func (*counter) complete() bool { return false }
func (*counter) close()         {}
