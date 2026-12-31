package observe

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// unmatched is the route of a request no pattern matched.
const unmatched = "unmatched"

// Handler wraps next with request ids, a log line and metrics per request.
// quiet routes (health checks, scrapes) log at debug level only, so a
// probe every few seconds does not fill the log. A handler that panics is
// logged with the request id and its stack, counted, and answered with 500.
func Handler(next http.Handler, log *slog.Logger, m *Requests, quiet ...string) http.Handler {
	o := &observer{log: log, m: m, quiet: map[string]bool{}}
	for _, q := range quiet {
		o.quiet[q] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		if m.Work != nil {
			r = r.WithContext(m.Work.Request(r.Context(), r.Header.Get("traceparent")))
		}
		id := r.Header.Get(spec.HeaderRequestID)
		if !acceptableID(id) {
			id = newID()
		}
		w.Header().Set(spec.HeaderRequestID, id)
		r = r.WithContext(withRequestID(r.Context(), id))
		rec := &recorder{ResponseWriter: w}
		defer func() { //nolint:contextcheck // it reads the request's own context
			if p := recover(); p != nil {
				if p == any(http.ErrAbortHandler) {
					if m.Work != nil {
						tracework.Finish(r.Context(), routeOf(r))
					}
					panic(p) // net/http's way to drop a connection on purpose
				}
				o.recovered(rec, r, id, p)
			}
			o.finish(rec, r, id, time.Since(start))
		}()
		next.ServeHTTP(rec, r)
	})
}

type observer struct {
	log   *slog.Logger
	m     *Requests
	quiet map[string]bool
}

// recovered logs and counts a panic, and answers 500 if nothing was sent.
func (o *observer) recovered(rec *recorder, r *http.Request, id string, p any) {
	o.m.panics.Add(1)
	o.log.LogAttrs(r.Context(), slog.LevelError, "panic", slog.String("request_id", id), slog.String("method", r.Method),
		slog.String("route", routeOf(r)), slog.String("panic", fmt.Sprint(p)), slog.String("stack", string(debug.Stack())))
	if rec.status == 0 {
		http.Error(rec, "something went wrong on the server", http.StatusInternalServerError)
	}
}

// routeOf is the pattern the ServeMux matched ("GET /api/v1/threads/{id}"), so
// ids from the path never reach a label or the log.
func routeOf(r *http.Request) string {
	if r.Pattern == "" {
		return unmatched
	}
	return r.Pattern
}

func (o *observer) finish(rec *recorder, r *http.Request, id string, d time.Duration) {
	route, status := routeOf(r), rec.statusCode()
	h := o.m.observe(route, status, d)
	if o.m.Work != nil {
		n, q := tracework.Finish(r.Context(), route)
		h.statements.Add(n)
		h.queued.Add(q)
	}
	level := slog.LevelInfo
	if o.quiet[route] {
		level = slog.LevelDebug
	}
	ctx := r.Context()
	if o.log.Enabled(ctx, level) {
		o.log.LogAttrs(ctx, level, "request", slog.String("request_id", id), slog.String("method", r.Method),
			slog.String("route", route), slog.Int("status", status),
			slog.Float64("duration_ms", float64(d.Microseconds())/1000), slog.Int64("bytes", rec.bytes))
	}
}

// recorder notes the status and the size of a response. It passes Flush
// and Unwrap through, so streams and http.ResponseController still work.
type recorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (r *recorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(p)
	r.bytes += int64(n)
	return n, err
}

// Flush sends buffered data to the client (server-sent events, MCP).
func (r *recorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		if r.status == 0 {
			r.status = http.StatusOK
		}
		f.Flush()
	}
}

// Unwrap gives http.ResponseController the underlying writer.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *recorder) statusCode() int {
	if r.status == 0 {
		return http.StatusOK
	}
	return r.status
}
