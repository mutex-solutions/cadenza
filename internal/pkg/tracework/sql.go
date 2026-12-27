package tracework

import (
	"context"
	"strings"
	"time"
)

// SQL receives the driver text, never the bound values. Only the sqlc name
// survives. Handwritten queries get a fixed operation, never a text excerpt.
func SQL(ctx context.Context, query string, start time.Time) {
	w := current(ctx)
	if w == nil {
		return
	}
	w.statements.Add(1)
	if w.m.Tracer != nil {
		w.timed(ctx, "sql."+statement(query), start)
	}
}

func statement(q string) string {
	if rest, ok := strings.CutPrefix(q, "-- name: "); ok {
		name, kind, found := strings.Cut(rest, " :")
		if found && validName(name) && strings.Contains(kind, "\n") {
			return name
		}
	}
	word, _, _ := strings.Cut(strings.TrimSpace(q), " ")
	switch word {
	case "SELECT", "INSERT", "UPDATE", "DELETE", "WITH", "PRAGMA":
		return word
	}
	return "statement"
}

func validName(name string) bool {
	if len(name) == 0 || len(name) > 96 {
		return false
	}
	for _, c := range name {
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' {
			continue
		}
		return false
	}
	return true
}
