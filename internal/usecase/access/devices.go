package access

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Device approval: a new phone or browser asks to connect and shows a code;
// a device that is already signed in, or the server console in Local mode,
// approves it once. In Local mode the device then holds a long web session
// tied to it, so removing the device signs it out. In Public mode it becomes
// a sign-in of the account that approved it.

// Device lifetimes.
const (
	DeviceRequestTTL = 10 * time.Minute
	// DeviceSessionTTL is how long an approved device stays signed in
	// without being approved again.
	DeviceSessionTTL = 365 * 24 * time.Hour
)

// PrefixConsole marks the server console's key: written to the data folder
// at start, readable only by the account running the server.
const PrefixConsole = "cz_ck_"

// Device request statuses. Claimed means the device collected its session;
// cancelled means it backed out or asked again.
const (
	DeviceRequestPending   = "pending"
	DeviceRequestApproved  = "approved"
	DeviceRequestDenied    = "denied"
	DeviceRequestClaimed   = "claimed"
	DeviceRequestCancelled = "cancelled"
)

// The kinds of device that ask to connect.
const (
	DeviceKindPhone   = "phone"
	DeviceKindBrowser = "browser"
)

// TrustedDevice is a phone or browser approved in Local mode.
type TrustedDevice struct {
	ID    string
	Owner kernel.OwnerID
	Name  string
	Kind  string // DeviceKindPhone, DeviceKindBrowser, or "" for older rows
	// InstallHash is a hash of the id the phone or browser keeps, or "".
	InstallHash string
	CreatedAt   time.Time
	LastSeenAt  time.Time
	RemovedAt   *time.Time
}

// Removed reports whether the owner removed the device.
func (d *TrustedDevice) Removed() bool { return d.RemovedAt != nil }

// DeviceRequest is one new device asking to connect.
type DeviceRequest struct {
	ID         string
	Code       string
	SecretHash string
	Name       string
	Status     string
	// InstallHash is a hash of the id the phone or browser keeps, or "": a
	// new request from the same install replaces its older ones.
	InstallHash string
	Kind        string         // DeviceKindPhone or DeviceKindBrowser
	Where       string         // the address that asked
	Owner       kernel.OwnerID // set on approval
	DeviceID    string         // set on approval
	// ApprovedBy is set on the request only in Public mode.
	ApprovedBy string
	CreatedAt  time.Time
	ExpiresAt  time.Time
}

// Expired reports whether the request can no longer be approved or claimed.
func (d *DeviceRequest) Expired(now time.Time) bool { return !now.Before(d.ExpiresAt) }

// DeviceRepo is the storage device approval needs.
type DeviceRepo interface {
	CreateTrustedDevice(ctx context.Context, d *TrustedDevice) error
	GetTrustedDevice(ctx context.Context, id string) (*TrustedDevice, error)
	ListTrustedDevices(ctx context.Context, owner kernel.OwnerID) ([]TrustedDevice, error)
	// TouchTrustedDevice records when a device was last seen; nothing once removed.
	TouchTrustedDevice(ctx context.Context, id string, at time.Time) error
	// RemoveTrustedDevice removes a device that isn't removed and deletes its
	// web sessions; a NotFound error if there is no such device.
	RemoveTrustedDevice(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error
	// RetireTrustedDevice and EndDeviceSessions are the two halves of it, for
	// what has to look at the web sessions in between.
	RetireTrustedDevice(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error
	EndDeviceSessions(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error

	// CreateDeviceRequest stores d; a Conflict error if another live request
	// (pending or approved) has its code.
	CreateDeviceRequest(ctx context.Context, d *DeviceRequest) error
	// DeviceRequestCodeTaken reports whether a live request has code.
	DeviceRequestCodeTaken(ctx context.Context, code string) (bool, error)
	// CountWaitingDeviceRequests counts the pending requests not expired at now.
	CountWaitingDeviceRequests(ctx context.Context, now time.Time) (int, error)
	GetDeviceRequest(ctx context.Context, id string) (*DeviceRequest, error)
	GetPendingDeviceRequestByCode(ctx context.Context, code string) (*DeviceRequest, error)
	ListPendingDeviceRequests(ctx context.Context, now time.Time) ([]DeviceRequest, error)
	// UpdateDeviceRequest stores d if the stored request still has status
	// from; a Conflict error if it moved on meanwhile.
	UpdateDeviceRequest(ctx context.Context, d *DeviceRequest, from string) error
	// CancelDeviceRequestsFrom cancels the requests an install still has
	// open, approved or not.
	CancelDeviceRequestsFrom(ctx context.Context, installHash string) error
	// CancelApprovedDeviceRequests cancels every request owner approved that
	// no device has collected yet, those of the server console too. What one
	// sign-in approved ends with that sign-in (SigninRepo).
	CancelApprovedDeviceRequests(ctx context.Context, owner kernel.OwnerID) error
	// RecordLocalApproval keeps the link after the request itself expires.
	RecordLocalApproval(ctx context.Context, d *DeviceRequest, by string) error
	// LocalApprover is the device that approved this one in Local mode, as
	// RecordLocalApproval kept it; "" for one the server console approved.
	LocalApprover(ctx context.Context, deviceID string) (string, error)
	// TrustedDeviceSignedIn reports whether owner's device isn't removed and
	// still has a web session at now.
	TrustedDeviceSignedIn(ctx context.Context, owner kernel.OwnerID, id string, now time.Time) (bool, error)
	// ListDeviceApprovals maps each device to what hangs on it: the devices it
	// approved, and the apps signed in from it.
	ListDeviceApprovals(ctx context.Context, owner kernel.OwnerID) (map[string][]string, error)
	DeleteDeviceRequestsBefore(ctx context.Context, before time.Time) error
}

// EnableLocalMode turns on device approval and accepts consoleKey (from the
// server's data folder) as the owner. Call it once, before serving.
func (s *Service) EnableLocalMode(consoleKey string) {
	s.local = true
	s.consoleHash = kernel.HashSecret(consoleKey)
}

// UseLocalMode makes device approval follow the server's effective mode, so
// switching between Public and Local takes effect without a restart.
func (s *Service) UseLocalMode(local func() bool) { s.liveLocal = local }

func (s *Service) isLocal() bool {
	if s.liveLocal != nil {
		return s.liveLocal()
	}
	return s.local
}

// NewConsoleKey returns a fresh key for the server console.
func NewConsoleKey() string { return kernel.NewSecret(PrefixConsole) }

func (s *Service) authConsole(ctx context.Context, token string) (*accessdomain.Principal, error) {
	if !s.isLocal() || !kernel.SecretEqual(s.consoleHash, kernel.HashSecret(token)) {
		return nil, kernel.Unauthorized("not this server's console key").WithFix("run the command on the server, as the account running it")
	}
	o, err := s.store.GetOwner(ctx)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.Conflict("the server is not set up yet").WithFix("open the app on this computer to set it up")
	}
	if err != nil {
		return nil, err
	}
	return s.person(ctx, o.ID)
}

// checkDevice keeps a web session tied to a device only while the device is
// approved, records when it was last seen and returns its name.
func (s *Service) checkDevice(ctx context.Context, id string) (string, error) {
	d, err := s.store.GetTrustedDevice(ctx, id)
	if kernel.Is(err, kernel.KindNotFound) || (err == nil && d.Removed()) {
		return "", kernel.Unauthorized("this device was removed").WithFix("connect it again from a device you trust")
	}
	if err != nil {
		return "", err
	}
	now := s.clock.Now()
	if now.Sub(d.LastSeenAt) < accessdomain.TouchEvery {
		return d.Name, nil
	}
	return d.Name, s.store.TouchTrustedDevice(ctx, d.ID, now)
}

func deviceName(name string) string {
	name = clipName(name)
	if name == "" {
		return "New device"
	}
	return name
}
