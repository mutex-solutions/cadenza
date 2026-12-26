package observe

import (
	"fmt"
	"io"
)

func (m *Requests) writeWork(w io.Writer, routes []string) {
	if m.Work == nil {
		return
	}
	header(w, "cadenza_sql_statements_total", "counter", "Statements of completed requests by route.")
	for _, r := range routes {
		fmt.Fprintf(w, "cadenza_sql_statements_total{route=%s} %d\n", quote(r), m.times[r].statements.Load())
	}
	header(w, "cadenza_write_queue_seconds_total", "counter", "Seconds waiting for the SQLite writer by route.")
	for _, r := range routes {
		fmt.Fprintf(w, "cadenza_write_queue_seconds_total{route=%s} %s\n", quote(r), formatFloat(float64(m.times[r].queued.Load())/1e9))
	}
	header(w, "cadenza_waits_active", "gauge", "Calls waiting for an event.")
	fmt.Fprintf(w, "cadenza_waits_active %d\n", m.Work.Waits.Load())
	header(w, "cadenza_wait_wakes_total", "counter", "Events that woke a waiting agent.")
	fmt.Fprintf(w, "cadenza_wait_wakes_total %d\n", m.Work.Wakes.Load())
	header(w, "cadenza_stream_deliveries_total", "counter", "Live and replayed event delivery attempts.")
	fmt.Fprintf(w, "cadenza_stream_deliveries_total %d\n", m.Work.Streams.Load())
}
