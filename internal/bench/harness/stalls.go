package harness

import (
	"fmt"
	"math"
	"os"
	"runtime/metrics"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
)

// stallWatch measures what stopped between watchStalls and done, so a slow
// window can be told apart: the server alone, the whole process (the Go
// runtime stopping the world) or the machine (its disk or its CPUs).
type stallWatch struct {
	io, cpu time.Duration
	pauses  []metrics.Sample
}

// stallNoted is the least stall, in milliseconds, the log mentions.
const stallNoted = 50

// The runtime's stop-the-world pauses, as histograms of seconds.
var pauseMetrics = []string{"/sched/pauses/total/gc:seconds", "/sched/pauses/total/other:seconds"}

func watchStalls() stallWatch {
	return stallWatch{io: pressure("io"), cpu: pressure("cpu"), pauses: readPauses()}
}

// done reports the stalls since the watch began; l is the load that ran
// meanwhile, slowest its slowest request in milliseconds.
func (s stallWatch) done(l *openLoop, slowest float64) result.Stalls {
	out := result.Stalls{SlowestMs: slowest, GeneratorMs: millis(l.gap),
		IOMs: millis(pressure("io") - s.io), CPUMs: millis(pressure("cpu") - s.cpu)}
	for i, now := range readPauses() {
		before, after := s.pauses[i].Value, now.Value
		if before.Kind() != metrics.KindFloat64Histogram || after.Kind() != metrics.KindFloat64Histogram {
			continue
		}
		h := after.Float64Histogram()
		out.PauseMs = max(out.PauseMs, 1000*longestNew(h.Buckets, before.Float64Histogram().Counts, h.Counts))
	}
	return out
}

func readPauses() []metrics.Sample {
	out := make([]metrics.Sample, len(pauseMetrics))
	for i, name := range pauseMetrics {
		out[i].Name = name
	}
	metrics.Read(out)
	return out
}

// longestNew is the upper edge of the highest histogram bucket that gained
// a sample between before and after (the lower edge when it has no upper
// one), zero when none did. A histogram has one more edge than buckets.
func longestNew(edges []float64, before, after []uint64) float64 {
	for i := len(after) - 1; i >= 0; i-- {
		if i < len(before) && after[i] == before[i] {
			continue
		}
		if hi := edges[i+1]; !math.IsInf(hi, 1) {
			return hi
		}
		return edges[i]
	}
	return 0
}

// pressure is how long some task on this machine has waited for what
// ("io" or "cpu") since it started: Linux's pressure stall information,
// zero where the kernel does not report it.
func pressure(what string) time.Duration {
	b, err := os.ReadFile("/proc/pressure/" + what)
	if err != nil {
		return 0
	}
	return parsePressure(string(b))
}

// parsePressure reads the total of the "some" line, which is in microseconds:
// "some avg10=0.00 avg60=0.00 avg300=0.65 total=3098052452".
func parsePressure(text string) time.Duration {
	for line := range strings.SplitSeq(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "some" {
			continue
		}
		for _, f := range fields[1:] {
			if v, ok := strings.CutPrefix(f, "total="); ok {
				us, _ := strconv.ParseInt(v, 10, 64)
				return time.Duration(us) * time.Microsecond
			}
		}
	}
	return 0
}

// stallNote is s for the log, empty when nothing stood out.
func stallNote(s result.Stalls) string {
	if max(s.SlowestMs, s.GeneratorMs, s.PauseMs, s.IOMs, s.CPUMs) < stallNoted {
		return ""
	}
	return fmt.Sprintf("; slowest request %.0f ms, generator stopped %.0f ms, runtime pause %.0f ms, waiting for disk %.0f ms, for CPU %.0f ms",
		s.SlowestMs, s.GeneratorMs, s.PauseMs, s.IOMs, s.CPUMs)
}

func millis(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
