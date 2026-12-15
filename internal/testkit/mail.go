package testkit

import (
	"context"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// Mail is an outbox that keeps every message instead of sending it.
type Mail struct {
	mu   sync.Mutex
	Off  bool // Configured reports false: the server can't send email
	sent []access.Mail
}

// Configured reports whether sending is on.
func (m *Mail) Configured() bool { return !m.Off }

// Send keeps the message.
func (m *Mail) Send(_ context.Context, msg access.Mail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, msg)
	return nil
}

// Sent returns the messages sent so far.
func (m *Mail) Sent() []access.Mail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]access.Mail(nil), m.sent...)
}
