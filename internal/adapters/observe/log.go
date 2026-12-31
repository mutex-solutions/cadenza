package observe

import (
	"context"
	"log/slog"
	"regexp"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// requestIDField is the log's name for a request's id.
const requestIDField = "request_id"

type requestIDKey struct{}

func withRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// Log is l for a whole server. A line written with a request's context gets
// the request's id, unless it has one, and the text of an error or a panic
// keeps what failed but not whom it was for: an address loses all after its
// host, and an email address is left out.
func Log(l *slog.Logger) *slog.Logger {
	if _, ok := l.Handler().(serverLog); ok {
		return l
	}
	return slog.New(serverLog{l.Handler()})
}

type serverLog struct{ slog.Handler }

func (l serverLog) WithAttrs(a []slog.Attr) slog.Handler {
	clean := make([]slog.Attr, len(a))
	for i := range a {
		clean[i] = withoutWhom(a[i])
	}
	return serverLog{l.Handler.WithAttrs(clean)}
}

func (l serverLog) WithGroup(name string) slog.Handler { return serverLog{l.Handler.WithGroup(name)} }

func (l serverLog) Handle(ctx context.Context, r slog.Record) error {
	id, _ := ctx.Value(requestIDKey{}).(string)
	out := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == requestIDField {
			id = ""
		}
		out.AddAttrs(withoutWhom(a))
		return true
	})
	if id != "" {
		out.AddAttrs(slog.String(requestIDField, id))
	}
	return l.Handler.Handle(ctx, out)
}

var (
	// webAddress is a URL: scheme and any name and password, host, and the rest.
	webAddress   = regexp.MustCompile(`(\b[A-Za-z][A-Za-z0-9+.-]*://)(?:[^\s/?#"'<>@]*@)?([^\s/?#"'<>]+)[/?#][^\s"'<>]+`)
	emailAddress = regexp.MustCompile(`[^\s"'<>()\[\]:;,@/]+@[\pL\pN-]+(?:\.[\pL\pN-]+)+`)
)

// withoutWhom is a, shortened when it is an error or the text of one.
func withoutWhom(a slog.Attr) slog.Attr {
	var text string
	if err, ok := a.Value.Any().(error); ok {
		text = kernel.LogText(err)
	} else if a.Value.Kind() == slog.KindString && (a.Key == "error" || a.Key == "err" || a.Key == "panic") {
		text = a.Value.String()
	} else {
		return a
	}
	text = webAddress.ReplaceAllString(text, "$1$2/…")
	return slog.String(a.Key, emailAddress.ReplaceAllString(text, "(an address)"))
}
