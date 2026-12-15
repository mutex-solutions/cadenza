// Package notify decides when the owner is told something (plan D14,
// ADR-0016): which kinds notify, private titles, quiet hours and one
// notification per event. It sends through every registered device's
// provider and logs each send.
package notify

import (
	"context"
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/eventlog"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/library"
)

// Message is what a notification shows. With private titles on (the
// default) Title and Body hold no text an agent wrote.
type Message struct {
	Kind     string            `json:"kind"` // spec.Notify*: all a push relay carries, with ThreadID and Badge
	Title    string            `json:"title"`
	Body     string            `json:"body"`
	ThreadID string            `json:"thread_id,omitempty"`
	URL      string            `json:"url,omitempty"` // path in the app, e.g. /a/t_81
	Badge    int               `json:"badge"`         // how many things need the owner, for the app icon
	Data     map[string]string `json:"data,omitempty"`
}

// Result of one send.
type Result struct {
	// Gone means the device token is no longer valid (unsubscribed,
	// uninstalled); the device should be disabled.
	Gone bool
	// ProviderID is the provider's id for the send, e.g. an Expo ticket id.
	ProviderID string
}

// Sender delivers to one provider. Implementations: adapter/webpush (also
// UnifiedPush), adapter/relaypush, adapter/expopush, adapter/fcm. Token is
// the provider-specific device token as registered (spec.DeviceInput.Token).
type Sender interface {
	Provider() string // "webpush", "unifiedpush", "relay", "expo", "fcm"
	Send(ctx context.Context, token json.RawMessage, msg Message) (Result, error)
}

// Describer explains an event (implemented by library.Service).
type Describer interface {
	Describe(ctx context.Context, e eventlog.Event) (library.EventInfo, error)
}

// Counter counts what waits for the owner, for badges (library.Service).
type Counter interface {
	NeedsYou(ctx context.Context, owner kernel.OwnerID) (int, error)
}
