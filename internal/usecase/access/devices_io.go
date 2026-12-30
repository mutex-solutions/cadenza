package access

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// DeviceAsk is a new phone or browser asking to connect.
type DeviceAsk struct {
	Name string
	// InstallID is the random id this install keeps, or "": asking again
	// from the same install replaces its earlier request.
	InstallID string
	Kind      string // DeviceKindPhone or DeviceKindBrowser; anything else is unknown and signs in as a browser
	Where     string // the address asking
}

// DevicePoll answers a device checking on its request. Cookie is the session
// a browser keeps as its cookie until CookieUntil, the first time it collects
// an approval; "" otherwise.
type DevicePoll struct {
	Out         DevicePollOutput
	Cookie      string
	CookieUntil time.Time
	// signin is the sign-in made by code in Public mode, for the email
	// telling the account about it.
	signin *CodeApproval
}

// CodeApproval is a device signed in to an account by code: its name, the
// address it asked from and the device that approved it.
type CodeApproval struct {
	Account kernel.OwnerID
	Device  string
	Where   string
	By      string
}

// DeviceRequestOutput is the code the new device shows, and the secret it
// keeps to collect its sign-in once approved.
type DeviceRequestOutput struct {
	RequestID string `json:"request_id"`
	Code      string `json:"code"`   // shown on the new device, typed or confirmed on a trusted one, e.g. "KQ7-4XM"
	Secret    string `json:"secret"` // proves this device asked; never shown
	Expires   int64  `json:"expires"`
	ExpiresIn int    `json:"expires_in,omitempty"` // seconds
}

// Device request statuses, as the new device sees them.
const (
	DevicePending  = "pending"
	DeviceApproved = "approved"
	DeviceDenied   = "denied"
	DeviceExpired  = "expired"
)

// DevicePollOutput is the state of a device's request. Token is returned
// once, on the first poll after approval; browsers also get the cookie. In
// Public mode a phone's token is its access token, renewed with RefreshToken
// (AppTokenInput), and Expires is when the access token runs out.
type DevicePollOutput struct {
	Status       string `json:"status"`
	DeviceID     string `json:"device_id,omitempty"`
	Token        string `json:"token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Expires      int64  `json:"expires,omitempty"`
	ExpiresIn    int    `json:"expires_in,omitempty"` // seconds
	// Account is the account the device signed in to (Public mode), for
	// it to show: a person can see they joined someone else's by mistake.
	Account string `json:"account,omitempty"`
}

// PendingDevice is a device waiting for approval.
type PendingDevice struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Code      string `json:"code"`
	Kind      string `json:"kind"`            // "phone" or "browser"
	Where     string `json:"where,omitempty"` // the address that asked
	CreatedAt int64  `json:"created_at"`
	Expires   int64  `json:"expires"`
}

// PendingDeviceList is every device waiting for approval.
type PendingDeviceList struct {
	Requests []PendingDevice `json:"requests"`
}

// TrustedDeviceView is an approved phone or browser (a client).
type TrustedDeviceView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	CreatedAt  int64  `json:"created_at"`
	LastSeenAt int64  `json:"last_seen_at"`
	// EndRefused is true when the caller can't remove this one.
	EndRefused bool `json:"end_refused,omitempty"`
}

// TrustedDeviceList is the approved devices.
type TrustedDeviceList struct {
	Devices []TrustedDeviceView `json:"devices"`
}
