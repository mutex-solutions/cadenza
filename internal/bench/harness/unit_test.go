package harness

import (
	"math"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/budget"
	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
	"github.com/mutex-solutions/cadenza/internal/bench/result"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestEverySpecEndpointIsMeasuredOrExplained(t *testing.T) {
	measured := map[string]bool{}
	names := map[string]bool{}
	for _, a := range Actions() {
		if names[a.Name] {
			t.Errorf("two actions named %s", a.Name)
		}
		names[a.Name] = true
		if _, ok := spec.Lookup(a.Endpoint); !ok {
			t.Errorf("%s exercises unknown endpoint %s", a.Name, a.Endpoint)
		}
		if (a.Call == nil) == (a.Measure == nil) {
			t.Errorf("%s needs exactly one of Call and Measure", a.Name)
		}
		if _, ok := budget.Actions[a.Name]; !ok {
			t.Errorf("%s has no budget in internal/bench/budget", a.Name)
		}
		measured[a.Endpoint] = true
	}
	for _, e := range spec.Endpoints {
		if !measured[e.Name] && Unmeasured[e.Name] == "" {
			t.Errorf("endpoint %s is neither measured nor listed in Unmeasured with a reason", e.Name)
		}
		if measured[e.Name] && Unmeasured[e.Name] != "" {
			t.Errorf("endpoint %s is measured but also listed as unmeasured", e.Name)
		}
	}
	for name := range budget.Actions {
		if !names[name] {
			t.Errorf("budget for %s, which no action measures", name)
		}
	}
}

func TestDetectLeak(t *testing.T) {
	series := func(perRequest, noiseMB float64) []result.HeapSample {
		var s []result.HeapSample
		for i := range 20 {
			jitter := noiseMB
			if i%2 == 0 {
				jitter = -noiseMB
			}
			reqs := i * 1000
			s = append(s, result.HeapSample{Requests: reqs, HeapMB: 10 + (float64(reqs)*perRequest)/(1<<20) + jitter})
		}
		return s
	}
	if fit, leak, _ := detectLeak(series(4096, 0.5), 512); !leak || fit.Slope < 3500 || fit.Slope > 4700 {
		t.Fatalf("4 KB per request not detected: %+v", fit)
	}
	if fit, leak, _ := detectLeak(series(0, 0.5), 512); leak {
		t.Fatalf("flat noisy heap called a leak: %+v", fit)
	}
	if fit, leak, _ := detectLeak(series(100, 0.01), 512); leak {
		t.Fatalf("slow steady growth under the limit called a leak: %+v", fit)
	}
	// The warm-up is left out: early growth (caches filling) is not a leak.
	warm := series(0, 0.1)
	for i := range 5 {
		warm[i].HeapMB -= float64(5-i) * 3
	}
	if fit, leak, _ := detectLeak(warm, 512); leak {
		t.Fatalf("warm-up growth called a leak: %+v", fit)
	}
	if _, leak, _ := detectLeak(series(4096, 0)[:3], 512); leak {
		t.Fatal("too few samples should not decide")
	}
	// A server that falls behind holds the waiting requests' buffers: that
	// jump is a backlog, not a leak, and the soak is reported as degraded.
	jam := series(0, 0.1)
	for i := 12; i < 20; i++ {
		jam[i].HeapMB += 60
		jam[i].InFlight = 2000
	}
	if fit, leak, degraded := detectLeak(jam, 512); leak || !degraded {
		t.Fatalf("backlog: leak %v degraded %v fit %+v", leak, degraded, fit)
	}
}

func TestGraceful(t *testing.T) {
	cases := []struct {
		s    result.Step
		want bool
	}{
		{result.Step{Requests: 1000, Dropped: 400, Errors: 10, AchievedRPS: 900}, true}, // slow, queueing, still serving
		{result.Step{Requests: 1000, Errors: 300, AchievedRPS: 900}, false},             // failing requests
		{result.Step{Requests: 1000, AchievedRPS: 100}, false},                          // throughput collapsed
	}
	for i, c := range cases {
		if got := graceful(c.s, 1000); got != c.want {
			t.Errorf("case %d: graceful = %v", i, got)
		}
	}
}

func TestSettled(t *testing.T) {
	base := counts{goroutines: 10, conns: 1}
	if !settled(base, counts{goroutines: 15, conns: 5}) || settled(base, counts{goroutines: 16, conns: 1}) ||
		settled(base, counts{goroutines: 10, conns: 6}) {
		t.Fatal("settle rule wrong")
	}
}

func TestMixFollowsRates(t *testing.T) {
	l := newOpenLoop(nil, []Action{{Name: "a", Rate: 3}, {Name: "b", Rate: 1}})
	n := map[string]int{}
	for k := range 4000 {
		n[l.pick(k).Name]++
	}
	if n["a"] < 2950 || n["a"] > 3050 {
		t.Fatalf("picks %v, want 3:1", n)
	}
	if m := mix([]Action{{Name: "x", Rate: 1}, {Name: "y"}, {Name: "z", Rate: 1, Measure: answerToWait}}); len(m) != 0 {
		t.Fatalf("mix took actions without calls: %v", m)
	}
}

// A request is never due before the generator can send it; otherwise every
// latency carries the wait for its turn, a whole interval at low rates.
func TestRequestsAreSentWhenTheyAreDue(t *testing.T) {
	for _, rate := range []float64{0.7, 50, 75, 300, 1000, 12345} {
		for _, k := range []int{0, 1, 2, 99, 100000} {
			at := dueAt(k, rate)
			if dueBy(at-time.Microsecond, rate) > k {
				t.Errorf("rate %v: request %d is sent before it is due (%v)", rate, k, at)
			}
			if dueBy(at+time.Microsecond, rate) <= k {
				t.Errorf("rate %v: request %d is not sent once it is due (%v)", rate, k, at)
			}
		}
	}
}

func TestParsePressure(t *testing.T) {
	text := "some avg10=0.00 avg60=0.00 avg300=0.65 total=3098052\nfull avg10=0.00 avg60=0.00 avg300=0.54 total=1422537\n"
	if got := parsePressure(text); got != 3098052*time.Microsecond {
		t.Fatalf("pressure %v", got)
	}
	if got := parsePressure("nothing here"); got != 0 {
		t.Fatalf("no pressure line gave %v", got)
	}
}

func TestLongestNewPause(t *testing.T) {
	edges := []float64{0, 0.001, 0.01, 0.1, math.Inf(1)}
	cases := []struct {
		before, after []uint64
		want          float64
	}{
		{[]uint64{5, 1, 0, 0}, []uint64{9, 1, 0, 0}, 0.001}, // only short pauses were added
		{[]uint64{5, 1, 0, 0}, []uint64{9, 1, 1, 0}, 0.1},
		{[]uint64{5, 1, 0, 0}, []uint64{5, 1, 0, 1}, 0.1}, // no upper edge: the lower one
		{[]uint64{5, 1, 0, 0}, []uint64{5, 1, 0, 0}, 0},
	}
	for i, c := range cases {
		if got := longestNew(edges, c.before, c.after); got != c.want {
			t.Errorf("case %d: %v, want %v", i, got, c.want)
		}
	}
}

func TestParseSlow(t *testing.T) {
	f, err := ParseSlow("thread-view=5ms")
	if err != nil || f.SlowEndpoint != "thread-view" || f.Delay != 5*time.Millisecond {
		t.Fatalf("%+v %v", f, err)
	}
	for _, bad := range []string{"thread-view", "nope=1ms", "thread-view=soon"} {
		if _, err := ParseSlow(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestFaultDelaysOnlyItsEndpointAndLeaks(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	if h := (Fault{}).wrap(ok); h == nil {
		t.Fatal("no handler")
	}
	// The delayed endpoint waits a generous 300 ms and the undelayed one must
	// stay well under it: a busy CI runner (macOS especially) can take tens
	// of milliseconds for any single request.
	const delay = 300 * time.Millisecond
	h := Fault{SlowEndpoint: "thread-view", Delay: delay, LeakBytes: 1 << 20}.wrap(ok)
	took := func(path string) time.Duration {
		began := time.Now()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", path, nil))
		return time.Since(began)
	}
	if took("/api/v1/threads/t_1") < delay {
		t.Fatal("thread-view was not delayed")
	}
	if took("/api/v1/threads") >= delay/2 {
		t.Fatal("the library was delayed too")
	}
	before := heapMB()
	for range 20 {
		took("/api/v1/me")
	}
	grew := heapMB() - before
	runtime.KeepAlive(h)
	if grew < 15 {
		t.Fatalf("leak retained only %.1f MB", grew)
	}
}

func TestExpectedLoad(t *testing.T) {
	rps := ExpectedRPS(mix(Actions()))
	if rps < 10 || rps > 50 {
		t.Fatalf("expected load %.1f rps; the model is twenty agents and an owner on two devices", rps)
	}
}

// The machine library-search looks for exists in the small library of the
// query-growth check as in the large one, so both searches find rows.
func TestLibrarySearchFindsItsMachineInEveryLibrary(t *testing.T) {
	for _, s := range []dataset.Shape{dataset.Standard(), dataset.Standard().Scaled(growthArtifacts), dataset.Standard().Scaled(1), smallShape()} {
		if searchedMachine >= s.Machines {
			t.Errorf("a library of %d artifacts has %d machines: no %s to search for", s.Artifacts, s.Machines, dataset.MachineName(searchedMachine))
		}
	}
}
