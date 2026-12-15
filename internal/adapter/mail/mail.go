// Package mail sends Cadenza's email. Until a server has SMTP configured
// (build step 4 adds it), Log stands in: it records that an email would
// have gone out, never its text, which holds secret links.
package mail

import (
	"context"
	"log/slog"

	"github.com/mutex-solutions/cadenza/internal/sharing"
)

// Log is a mailer that only logs.
type Log struct {
	L *slog.Logger
}

var _ sharing.Mailer = Log{}

// Send logs the recipient and subject.
func (m Log) Send(_ context.Context, msg sharing.Mail) error {
	m.L.Warn("email not sent: this server has no SMTP configured", "to", msg.To, "subject", msg.Subject)
	return nil
}
