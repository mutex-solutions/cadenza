// The server's text log puts the message first and keeps each event on one line.

package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/mattn/go-isatty"
	"go.opentelemetry.io/otel/trace"
)

func terminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && (isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd()))
}

type textLog struct {
	out            io.Writer
	mu             *sync.Mutex
	level          slog.Level
	colour         bool
	prefix, fields string
}

func newTextLog(w io.Writer, level slog.Level) textLog {
	return textLog{out: w, mu: new(sync.Mutex), level: level, colour: terminal(w)}
}

func (h textLog) Enabled(_ context.Context, level slog.Level) bool { return level >= h.level }

func (h textLog) WithGroup(name string) slog.Handler {
	if name != "" {
		h.prefix += name + "."
	}
	return h
}

func (h textLog) WithAttrs(attrs []slog.Attr) slog.Handler {
	var b strings.Builder
	b.WriteString(h.fields)
	for _, a := range attrs {
		logField(&b, h.prefix, a)
	}
	h.fields = b.String()
	return h
}

func (h textLog) Handle(_ context.Context, r slog.Record) error {
	var b, fields strings.Builder
	level := fmt.Sprintf("%-5s", r.Level)
	if h.colour {
		level = levelColour(r.Level) + level + "\x1b[0m"
	}
	fmt.Fprintf(&b, "%s  %s  ", r.Time.Format(time.TimeOnly), level)
	fields.WriteString(h.fields)
	if r.Message == "request" && h.prefix == "" {
		requestLine(&b, &fields, r)
	} else {
		b.WriteString(oneLine(r.Message))
		r.Attrs(func(a slog.Attr) bool {
			logField(&fields, h.prefix, a)
			return true
		})
	}
	if fields.Len() > 0 {
		if h.colour {
			fmt.Fprintf(&b, "\x1b[2m%s\x1b[0m", fields.String())
		} else {
			b.WriteString(fields.String())
		}
	}
	b.WriteByte('\n')
	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := io.WriteString(h.out, b.String())
	return err
}

func levelColour(level slog.Level) string {
	switch {
	case level >= slog.LevelError:
		return "\x1b[31m"
	case level >= slog.LevelWarn:
		return "\x1b[33m"
	case level >= slog.LevelInfo:
		return "\x1b[36m"
	default:
		return "\x1b[2m"
	}
}

func oneLine(s string) string {
	if strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return strconv.Quote(s)
	}
	return s
}

func logField(b *strings.Builder, prefix string, a slog.Attr) {
	v := a.Value.Resolve()
	if v.Kind() == slog.KindGroup {
		if a.Key != "" {
			prefix += a.Key + "."
		}
		for _, item := range v.Group() {
			logField(b, prefix, item)
		}
	} else if !a.Equal(slog.Attr{}) {
		fmt.Fprintf(b, " %s=%s", logWord(prefix+a.Key), logWord(v.String()))
	}
}

func logWord(s string) string {
	if s == "" || strings.ContainsAny(s, " =\"") {
		return strconv.Quote(s)
	}
	return oneLine(s)
}

// The route is the matched pattern, often already prefixed with the method.
// Keep the request id for tracing; JSON retains the byte count as well.
func requestLine(b, fields *strings.Builder, r slog.Record) {
	var method, route, status, elapsed string
	r.Attrs(func(a slog.Attr) bool {
		switch a.Key {
		case "method":
			method = a.Value.String()
		case "route":
			route = a.Value.String()
		case "status":
			status = a.Value.String()
		case "duration_ms":
			elapsed = a.Value.String() + "ms"
		case "bytes":
		default:
			logField(fields, "", a)
		}
		return true
	})
	if _, path, ok := strings.Cut(route, " "); ok {
		route = path
	}
	fmt.Fprintf(b, "%s %s  %s  %s", oneLine(method), oneLine(route), oneLine(status), oneLine(elapsed))
}

// traceLog reads the span of each message, not the span that built the logger.
type traceLog struct{ slog.Handler }

func (l traceLog) Handle(ctx context.Context, r slog.Record) error {
	if id := trace.SpanContextFromContext(ctx).TraceID(); id.IsValid() {
		r.AddAttrs(slog.String("trace_id", id.String()))
	}
	return l.Handler.Handle(ctx, r)
}
func (l traceLog) WithAttrs(a []slog.Attr) slog.Handler { return traceLog{l.Handler.WithAttrs(a)} }
func (l traceLog) WithGroup(name string) slog.Handler   { return traceLog{l.Handler.WithGroup(name)} }
