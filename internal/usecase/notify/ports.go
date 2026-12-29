package notify

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Message is what a notification shows. Unless the owner chose everything,
// Title and Body hold no title and no words of an artifact, and no name an
// agent or a person made up, other than an @name; with "No names" they name
// nobody.
type Message struct {
	Kind     string            `json:"kind"` // notifydomain.Kind*: all a push relay carries, with ThreadID and Badge
	Title    string            `json:"title"`
	Body     string            `json:"body"`
	ThreadID string            `json:"thread_id,omitempty"` // or the request for a key
	URL      string            `json:"url,omitempty"`       // path in the app, e.g. /a/t_81
	Badge    int               `json:"badge"`               // how many things need the owner, for the app icon
	Data     map[string]string `json:"data,omitempty"`
	// Titled says Title and Body name somebody or something, which the owner
	// lets notifications show. The relay is sent them only then.
	Titled bool `json:"-"`
	// shared: the artifact is somebody else's, so each send first asks again
	// whether it still opens.
	shared bool
	// logged is the body for the delivery log where the log must not keep
	// Body: a question's own words show and are not stored again.
	logged   string
	allowed  []string // for a request for a key: the sign-ins it may reach
	attempt  int
	question string // never part of the push payload
	about    notifydomain.About
	activity string    // storage-only kind for comment and note cooldowns
	due      time.Time // when it should have been sent, for the pause after it; zero for now
}

// ErrDeliveryUnknown means the provider accepted the request but lost the
// confirmation. Record the error without sending the same summary again.
var ErrDeliveryUnknown = errors.New("notification delivery is unknown")

// Result of one send.
type Result struct {
	// Gone means the device token is no longer valid (unsubscribed,
	// uninstalled); the device should be disabled.
	Gone bool
	// ProviderID is the provider's id for the send, e.g. an Expo ticket id.
	ProviderID string
}

// Sender delivers to one provider. Token is the provider-specific device
// token as registered (DeviceInput.Token).
type Sender interface {
	Provider() string // "webpush", "unifiedpush", "relay", "expo", "fcm"
	Send(ctx context.Context, token json.RawMessage, msg Message) (Result, error)
}

// TokenValidator is optionally implemented by a sender that can reject a
// malformed or over-long device token at registration instead of failing
// every send later.
type TokenValidator interface {
	ValidateToken(token json.RawMessage) error
}

// Describer explains an event (implemented by library.Service).
type Describer interface {
	// Describe is a NotFound error for what e.Owner can't open any more.
	Describe(ctx context.Context, e eventlogdomain.Event) (library.EventInfo, error)
	// Opens reports whether the account can open an artifact now, its own or
	// somebody else's.
	Opens(ctx context.Context, account kernel.OwnerID, artifactID string) (bool, error)
}

// Counter counts what waits for the owner, for badges (library.Service).
type Counter interface {
	NeedsYou(ctx context.Context, owner kernel.OwnerID) (int, error)
}

// Events reads the stored change log after a sequence number, so a worker
// that fell behind the bus catches up instead of dropping events.
type Events interface {
	ListEventsAfter(ctx context.Context, after int64, limit int) ([]eventlogdomain.Event, error)
	// ListEvents is ListEventsAfter for one account.
	ListEvents(ctx context.Context, owner kernel.OwnerID, after int64, limit int) ([]eventlogdomain.Event, error)
}

// Settings stores the event log position between runs.
type Settings interface {
	GetSetting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error
}
