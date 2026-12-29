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
	// BadgeOthers is what needs the owner on the phone's other sources, as
	// the phone last told this one; a push's badge adds it.
	BadgeOthers int
	// Keys is whether the app on it can show a request to use a key.
	Keys bool
}

// Registration is what a device says of itself each time it registers. All of
// it replaces what the device said before.
type Registration struct {
	Name   string
	SignIn string // Device.SignIn
	Keys   bool   // Device.Keys
}

// Entry is one logged send (every send is logged), or one
// notification quiet hours held back (no device).
type Entry struct {
	ID         string
	Owner      kernel.OwnerID
	DeviceID   string
	QuestionID string // the question behind a held notification or retry
	Attempt    int    // next retry number for a failed question
	Provider   string
	Kind       string // Kind*
	Title      string
	Body       string
	ThreadID   string
	Status     string // sent, failed, held, summarizing, summarized
	Error      string
	CreatedAt  time.Time
	DueAt      time.Time // when it should have been sent, for a send or its retry; zero when unknown
	About      About     // set while the notification is held or claimed
}

// About is what a held notification is about, for what can be settled before
// its summary: the event's kind, what it refers to and the session it names.
type About struct{ Kind, RefID, SessionID string }

// Entry statuses.
const (
	StatusSent   = "sent"
	StatusFailed = "failed"
	// StatusHeld is a notification quiet hours held back; StatusSummarizing
	// claims it while its summary is being sent (still pending, so a restart
	// unclaims it), StatusDelivered records the summary reached a device (or
	// there was none) before finalizing, and StatusSummarized is its durable
	// final state. A crash before StatusDelivered can send the summary again.
	StatusHeld        = "held"
	StatusSummarizing = "summarizing"
	StatusDelivered   = "delivered"
	StatusSummarized  = "summarized"
)

// Repo stores devices, settings and the send log.
type Repo interface {
	CreateDevice(ctx context.Context, d *Device) error
	GetDevice(ctx context.Context, owner kernel.OwnerID, id string) (*Device, error)
	GetDeviceByToken(ctx context.Context, owner kernel.OwnerID, provider string, token json.RawMessage) (*Device, error)
	// EnableDevice turns a device on again, as it registered now.
	EnableDevice(ctx context.Context, owner kernel.OwnerID, id string, as Registration) error
	// DisableDevice turns a device off; one that is off keeps its time.
	DisableDevice(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error
	// DisableSignInDevice is DisableDevice while the device is still
	// registered from signIn, so it leaves one another sign-in took over.
	DisableSignInDevice(ctx context.Context, owner kernel.OwnerID, id, signIn string, at time.Time) error
	// MarkDeviceReached records when a push last arrived; nothing once the
	// device is off.
	MarkDeviceReached(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error
	// SetDeviceBadgeOthers sets an active device's BadgeOthers; not found
	// when it has none.
	SetDeviceBadgeOthers(ctx context.Context, owner kernel.OwnerID, id string, n int) error
	ListActiveDevices(ctx context.Context, owner kernel.OwnerID) ([]Device, error)
	// PruneDevices forgets the owner's devices that are off, but for the
	// keep turned off last.
	PruneDevices(ctx context.Context, owner kernel.OwnerID, keep int) error
	CreateNotification(ctx context.Context, e *Entry) error
	ListNotifications(ctx context.Context, owner kernel.OwnerID, limit int) ([]Entry, error)
	// AnsweredSincePost is whether this recipient answered before the given
	// post event, with no intervening version on the same artifact.
	AnsweredSincePost(ctx context.Context, owner kernel.OwnerID, threadID string, postSeq int64) (bool, error)
	// LastDueForThread is when the last send of kind on the thread, or of any
	// kind when empty, was due; when it was sent, if that is unknown.
	LastDueForThread(ctx context.Context, owner kernel.OwnerID, threadID, kind string) (time.Time, error)
	// LastFailedForDevice is when a device last had a failed notification of
	// one kind, or the zero time if none.
	LastFailedForDevice(ctx context.Context, owner kernel.OwnerID, deviceID, kind string) (time.Time, error)

	// EndQuestionRetries gives up the failed sends from before the cutoff:
	// they stay failed and are not pending any more.
	EndQuestionRetries(ctx context.Context, before time.Time) error
	// PendingQuestionRetries returns a bounded batch of failed sends before
	// the cutoff: at most perOwner of each account, the accounts taking turns.
	// TakeQuestionRetry claims one before sending again.
	PendingQuestionRetries(ctx context.Context, before time.Time, perOwner int) ([]Entry, error)
	TakeQuestionRetry(ctx context.Context, id string) (bool, error)

	// GetNotifySettings returns the stored settings JSON, or a NotFound error.
	GetNotifySettings(ctx context.Context, owner kernel.OwnerID) (json.RawMessage, error)
	SaveNotifySettings(ctx context.Context, owner kernel.OwnerID, settings json.RawMessage, at time.Time) error
	// ClaimEvent records that an event is handled; false if it already was.
	ClaimEvent(ctx context.Context, owner kernel.OwnerID, seq int64, at time.Time) (bool, error)
	// PruneClaims forgets handled events older than before.
	PruneClaims(ctx context.Context, before time.Time) error
	// PruneNotifications forgets sends about no artifact older than before.
	// Each account keeps its latest keep of them, and all that are held back.
	PruneNotifications(ctx context.Context, before time.Time, keep int) error
	// HeldOwners lists owners with notifications held back by quiet hours,
	// including ones claimed, delivered or still to finalize for a summary.
	HeldOwners(ctx context.Context) ([]kernel.OwnerID, error)
	// CountHeld is how many notifications quiet hours hold back for owner.
	CountHeld(ctx context.Context, owner kernel.OwnerID) (int, error)
	// DropClosedClaimed deletes and counts claimed notifications about
	// settled questions, questions of archived artifacts, or other people's
	// artifacts that owner can no longer open.
	DropClosedClaimed(ctx context.Context, owner kernel.OwnerID) (int, error)
	// ClaimedAbout lists the claimed notifications that have an About, with
	// the ids DropClaimed takes.
	ClaimedAbout(ctx context.Context, owner kernel.OwnerID) ([]Entry, error)
	// DropClaimed deletes one of them; false if it isn't claimed any more.
	DropClaimed(ctx context.Context, owner kernel.OwnerID, id string) (bool, error)
	// ClaimHeld moves the owner's held notifications to summarizing and
	// returns how many it claimed, so only one summary can go out.
	ClaimHeld(ctx context.Context, owner kernel.OwnerID) (int, error)
	// DeliverHeld marks the owner's summarizing notifications delivered once
	// the summary was sent (or there was no device), before finalizing them.
	DeliverHeld(ctx context.Context, owner kernel.OwnerID) (int, error)
	// FinishHeld marks the owner's delivered notifications summarized and
	// returns how many there were.
	FinishHeld(ctx context.Context, owner kernel.OwnerID) (int, error)
	// UnclaimHeld returns the owner's summarizing notifications to held so a
	// pending claim or failed summary is tried again later.
	UnclaimHeld(ctx context.Context, owner kernel.OwnerID) error
}
