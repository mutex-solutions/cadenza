package observe

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// unmatched is the route of a request no pattern matched.
const unmatched = "unmatched"

// Handler wraps next with request ids, a log line and metrics per request.
// quiet routes (health checks, scrapes) log at debug level only, so a
// probe every few seconds does not fill the log.
func Handler(next http.Handler, log *slog.Logger, m *Requests, quiet ...string) http.Handler {
	isQuiet := map[string]bool{}
	for _, q := range quiet {
		isQuiet[q] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := r.Header.Get(spec.HeaderRequestID)
		if !acceptableID(id) {
			id = newID()
		}
		w.Header().Set(spec.HeaderRequestID, id)
		rec := &recorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		// The ServeMux that routed the request wrote the pattern it matched
		// into r ("GET /v1/threads/{id}"): ids from the path never reach a
		// label or the log.
		route := r.Pattern
		if route == "" {
			route = unmatched
		}
		d := time.Since(start)
		status := rec.statusCode()
		m.Observe(route, status, d)
		level := slog.LevelInfo
		if isQuiet[route] {
			level = slog.LevelDebug
		}
		ctx := r.Context()
		if log.Enabled(ctx, level) {
			log.LogAttrs(ctx, level, "request", slog.String("request_id", id), slog.String("method", r.Method),
				slog.String("route", route), slog.Int("status", status),
				slog.Float64("duration_ms", float64(d.Microseconds())/1000), slog.Int64("bytes", rec.bytes))
		}
	})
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
