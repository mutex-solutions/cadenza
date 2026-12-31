package pace

import (
	"runtime"
	"testing"
)

func TestSerialGrowthUsesOneProcessorOnlyWhileMeasuring(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(2))
	check := func() {
		if n := runtime.GOMAXPROCS(0); n != 1 {
			t.Fatalf("measuring with %d processors, want 1", n)
		}
	}
	SerialGrowth(3, 2, check, check)
	if n := runtime.GOMAXPROCS(0); n != 2 {
		t.Errorf("left %d processors, want 2", n)
	}
}

// sum is what work writes, so that it is not left out as unused.
var sum int

func work(steps int) {
	for i := range steps {
		sum += i ^ sum
	}
}

// Work in proportion to its size stays near 1; work of which only a share
// grows with the square of the size is told from it.
func TestGrowthTellsASquareFromAProportion(t *testing.T) {
	const parts, size = 16, 1 << 22
	proportional := func(n int) func() { return func() { work(n) } }
	if g := Growth(parts, proportional(size/parts), proportional(size)); g > 2 {
		t.Errorf("work in proportion grows %.1f times", g)
	}
	// At full size three quarters of it are the square's.
	partly := func(n int) func() { return func() { work(n + 3*n*(n>>10)/(size>>10)) } }
	if g := Growth(parts, partly(size/parts), partly(size)); g < 2 {
		t.Errorf("work that grows with the square grows only %.1f times", g)
	}
}

// Work far shorter than a coarse clock's step is repeated until the clock
// shows it, so it never looks as if it had cost nothing.
func TestGrowthSeesVeryShortWork(t *testing.T) {
	const parts, size = 8, 1 << 14
	if g := Growth(parts, func() { work(size / parts) }, func() { work(size) }); g < 0.5 || g > 2 {
		t.Errorf("very short work in proportion grows %.2f times", g)
	}
}

// spread writes to a word in each of n pages of memory, in proportion to n.
func spread(n int) func() {
	const page = 4096 / 8
	words := make([]int, n*page)
	return func() {
		for range 8 {
			for i := range n {
				words[i*page+i%page] += i
			}
		}
	}
}

// Memory outside the processor's cache takes several times longer to answer.
// That is no more work.
func TestSerialGrowthCountsWorkAndNotTheWaitForMemory(t *testing.T) {
	c := openCounter()
	if c == nil {
		t.Skip("this system doesn't let a program count its own instructions")
	}
	c.close()
	const parts, size = 64, 1 << 15
	part, whole := spread(size/parts), spread(size)
	if g := SerialGrowth(3, parts, part, whole); g < 0.8 || g > 1.2 {
		t.Errorf("the same work, spread over more memory, grows %.2f times", g)
	}
	t.Logf("by its time it grows %.1f times", growth(processorTime, 3, parts, part, whole))
	square := func(n int) func() { return func() { work(n * (n >> 5)) } }
	if g := SerialGrowth(3, parts, square(size/parts), square(size)); g < parts/2 {
		t.Errorf("work that grows with the square grows only %.1f times in %d parts", g, parts)
	}
}
