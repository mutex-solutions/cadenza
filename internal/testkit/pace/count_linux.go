package pace

import (
	"encoding/binary"
	"os"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/unix"
)

// counter counts the instructions of one thread, without the system's own.
type counter struct {
	files  []int
	broken bool // it could not be read
}

// openCounter returns a counter of the calling thread, or nil where there is
// none: in many virtual machines and containers.
func openCounter() *counter {
	c := &counter{}
	for _, kind := range coreKinds() {
		fd, err := unix.PerfEventOpen(&unix.PerfEventAttr{
			Type: unix.PERF_TYPE_HARDWARE, Size: uint32(unsafe.Sizeof(unix.PerfEventAttr{})),
			Config:      kind<<32 | unix.PERF_COUNT_HW_INSTRUCTIONS,
			Read_format: unix.PERF_FORMAT_TOTAL_TIME_ENABLED | unix.PERF_FORMAT_TOTAL_TIME_RUNNING,
			Bits:        unix.PerfBitExcludeKernel | unix.PerfBitExcludeHv,
		}, 0, -1, -1, unix.PERF_FLAG_FD_CLOEXEC)
		if err != nil {
			c.close()
			return nil
		}
		c.files = append(c.files, fd)
	}
	return c
}

// coreKinds are the kinds of cores of a processor with fast and saving ones,
// each of which counts only what runs on it. Others have one kind, 0.
func coreKinds() []uint64 {
	var kinds []uint64
	for _, name := range []string{"cpu_core", "cpu_atom"} {
		b, err := os.ReadFile("/sys/bus/event_source/devices/" + name + "/type")
		if err != nil {
			continue
		}
		if kind, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 32); err == nil {
			kinds = append(kinds, kind)
		}
	}
	if len(kinds) == 0 {
		return []uint64{0}
	}
	return kinds
}

// values are what was counted, how long the thread ran, and for how much of
// that it was counted.
func (c *counter) values() (n, ran, counted uint64) {
	for _, fd := range c.files {
		var b [24]byte
		if got, err := unix.Read(fd, b[:]); err != nil || got != len(b) {
			c.broken = true
			return 0, 0, 0
		}
		n += binary.NativeEndian.Uint64(b[:])
		ran = max(ran, binary.NativeEndian.Uint64(b[8:]))
		counted += binary.NativeEndian.Uint64(b[16:])
	}
	return n, ran, counted
}

func (c *counter) read() int64 {
	n, _, _ := c.values()
	return int64(n) //nolint:gosec // years of instructions fit
}

// complete reports whether nothing the thread did was left out: a processor has
// few counters, and another program that counts can take their turn.
func (c *counter) complete() bool {
	n, ran, counted := c.values()
	return !c.broken && n > 0 && counted >= ran-ran/100
}

func (c *counter) close() {
	for _, fd := range c.files {
		_ = unix.Close(fd)
	}
}
