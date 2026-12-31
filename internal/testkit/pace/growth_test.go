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
	SerialGrowth(3, 2, 2, check, check)
	if n := runtime.GOMAXPROCS(0); n != 2 {
		t.Errorf("left %d processors, want 2", n)
	}
}

// countable skips a test of the measure itself where only the clock is left:
// on a busy machine the clock alone doesn't tell what such a test asks.
func countable(t *testing.T) {
	t.Helper()
	c := openCounter()
	if c == nil {
		t.Skip("this system doesn't let a program count its own instructions")
	}
	c.close()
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
	countable(t)
	const parts, size = 16, 1 << 22
	proportional := func(n int) func() { return func() { work(n) } }
	if g := Growth(parts, 2, proportional(size/parts), proportional(size)); g > 2 {
		t.Errorf("work in proportion grows %.1f times", g)
	}
	// At full size three quarters of it are the square's.
	partly := func(n int) func() { return func() { work(n + 3*n*(n>>10)/(size>>10)) } }
	if g := Growth(parts, 2, partly(size/parts), partly(size)); g < 2 {
		t.Errorf("work that grows with the square grows only %.1f times", g)
	}
}

// Work far shorter than a coarse clock's step is repeated until the clock
// shows it, so it never looks as if it had cost nothing.
func TestGrowthSeesVeryShortWork(t *testing.T) {
	countable(t)
	const parts, size = 8, 1 << 14
	if g := Growth(parts, 2, func() { work(size / parts) }, func() { work(size) }); g < 0.5 || g > 2 {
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
	countable(t)
	const parts, size = 64, 1 << 15
	part, whole := spread(size/parts), spread(size)
	if g := SerialGrowth(3, parts, 1.2, part, whole); g < 0.8 || g > 1.2 {
		t.Errorf("the same work, spread over more memory, grows %.2f times", g)
	}
	t.Logf("by its time it grows %.1f times", growth(processorTime, 3, parts, part, whole))
	square := func(n int) func() { return func() { work(n * (n >> 5)) } }
	if g := SerialGrowth(3, parts, 2, square(size/parts), square(size)); g < parts/2 {
		t.Errorf("work that grows with the square grows only %.1f times in %d parts", g, parts)
	}
}

// clock is one that only the test moves. It shows whole steps.
type clock struct{ now, step int64 }

func (c *clock) meter() meter {
	return meter{func() int64 { return c.now / c.step * c.step }, 100 * c.step}
}

func (c *clock) work(n int64) func() { return func() { c.now += n } }

// On a clock that nothing disturbs, growth is what it is, for work much shorter
// than the clock's step, too.
func TestGrowthOnAClockOfItsOwn(t *testing.T) {
	const parts = 8
	for _, n := range []int64{4, 4000} { // steps of a part; the clock shows every 1000th
		c := &clock{step: 1000}
		if g := growth(c.meter(), 3, parts, c.work(n), c.work(parts*n)); g < 0.9 || g > 1.1 {
			t.Errorf("%d steps in proportion grow %.2f times", n, g)
		}
		if g := growth(c.meter(), 3, parts, c.work(n), c.work(parts*parts*n)); g < 0.9*parts || g > 1.1*parts {
			t.Errorf("the square of %d steps grows %.2f times in %d parts", n, g, parts)
		}
	}
}

// A pause is over the limit once or a few times, a square each time.
func TestOnlyWhatIsOverTheLimitIsMeasuredAgain(t *testing.T) {
	for _, c := range []struct {
		name    string
		results []float64
		want    float64
		times   int
	}{
		{"at once", []float64{2, 9}, 2, 1},
		{"after a pause", []float64{3, 1.5, 9}, 1.5, 2},
		{"the fifth time", []float64{3, 4, 3, 5, 1, 9}, 1, 5},
		{"never", []float64{8, 7, 9, 8, 8, 1}, 7, 5},
	} {
		n := 0
		got := again(2, func() float64 { n++; return c.results[n-1] })
		if got != c.want || n != c.times {
			t.Errorf("%s: %.1f after %d measurements, want %.1f after %d", c.name, got, n, c.want, c.times)
		}
	}
}
