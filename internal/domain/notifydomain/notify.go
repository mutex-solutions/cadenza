package notifydomain

import (
	"context"
	"encoding/json"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Device is a phone or browser that receives notifications.
type Device struct {
	ID         string
	Owner      kernel.OwnerID
	Provider   string
	Token      json.RawMessage
	Name       string
	CreatedAt  time.Time
	LastOKAt   time.Time
	DisabledAt *time.Time
	// SignIn is the sign-in the device registered from (accessdomain's
	// Principal.SignIn); notifications stop when it ends. "" for none.
	SignIn string
}

// Entry is one logged send (plan C7: every send is logged), or one
// notification quiet hours held back (no device).
type Entry struct {
	ID        string
	Owner     kernel.OwnerID
	DeviceID  string
	Provider  string
	Kind      string // Kind*
	Title     string
	Body      string
	ThreadID  string
	Status    string // sent, failed, held, summarized
	Error     string
	CreatedAt time.Time
}

// Entry statuses.
const (
	StatusSent   = "sent"
	StatusFailed = "failed"
	// StatusHeld is a notification quiet hours held back; it becomes
	// StatusSummarized when the summary at their end goes out.
	StatusHeld       = "held"
	StatusSummarized = "summarized"
)

// Repo stores devices, settings and the send log.
type Repo interface {
	CreateDevice(ctx context.Context, d *Device) error
	GetDevice(ctx context.Context, owner kernel.OwnerID, id string) (*Device, error)
	GetDeviceByToken(ctx context.Context, owner kernel.OwnerID, provider string, token json.RawMessage) (*Device, error)
	UpdateDevice(ctx context.Context, d *Device) error
	ListActiveDevices(ctx context.Context, owner kernel.OwnerID) ([]Device, error)
	CreateNotification(ctx context.Context, e *Entry) error
	ListNotifications(ctx context.Context, owner kernel.OwnerID, limit int) ([]Entry, error)
	// LastSentForThread is when a notification about the thread last went out.
	LastSentForThread(ctx context.Context, owner kernel.OwnerID, threadID string) (time.Time, error)

	// GetNotifySettings returns the stored settings JSON, or a NotFound error.
	GetNotifySettings(ctx context.Context, owner kernel.OwnerID) (json.RawMessage, error)
	SaveNotifySettings(ctx context.Context, owner kernel.OwnerID, settings json.RawMessage, at time.Time) error
	// ClaimEvent records that an event is handled; false if it already was.
	ClaimEvent(ctx context.Context, owner kernel.OwnerID, seq int64, at time.Time) (bool, error)
	// PruneClaims forgets handled events older than before.
	PruneClaims(ctx context.Context, before time.Time) error
	// HeldOwners lists owners with notifications held back by quiet hours.
	HeldOwners(ctx context.Context) ([]kernel.OwnerID, error)
	// CountHeld is how many notifications quiet hours hold back for owner.
	CountHeld(ctx context.Context, owner kernel.OwnerID) (int, error)
	// ReleaseHeld marks the owner's held notifications summarized and
	// returns how many there were.
	ReleaseHeld(ctx context.Context, owner kernel.OwnerID) (int, error)
}
