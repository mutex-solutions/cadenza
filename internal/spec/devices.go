package spec

// A new phone or browser shows a code and is approved once: by the owner in
// Local mode (ModeLocal, account.go), by any signed-in person for their own
// account in Public mode.

// EventDeviceChanged is sent when a device asked to connect, was approved,
// denied or removed, or signed in or out. The app refreshes its device list
// and pending requests. With an artifact as its ref, its owner read it on
// one of their devices: what changed in it after the event's time is still
// unread.
const EventDeviceChanged = "device.changed"

// DeviceRequestInput is a new phone or browser asking to connect. No
// credentials needed; it shows the returned code to the person holding it.
type DeviceRequestInput struct {
	Name string `json:"name"` // e.g. "Pixel 9 (Chrome)"; shown before approving
	// InstallID is a random id the phone or browser makes once and keeps
	// (16 to 128 characters). Asking again from the same install replaces its
	// earlier request, so a retry never leaves two to approve.
	InstallID string `json:"install_id,omitempty"`
	Kind      string `json:"kind,omitempty"` // DeviceKindPhone or DeviceKindBrowser; Settings groups Clients by it
}

// Kinds of device asking to connect.
const (
	DeviceKindPhone   = "phone"
	DeviceKindBrowser = "browser"
)

// DeviceRequestOutput is the code the new device shows, and the secret it
// keeps to collect its sign-in once approved.
type DeviceRequestOutput struct {
	RequestID string `json:"request_id"`
	Code      string `json:"code"`   // shown on the new device, typed or confirmed on a trusted one, e.g. "KQ7-4XM"
	Secret    string `json:"secret"` // proves this device asked; never shown
	Expires   int64  `json:"expires"`
	// ExpiresIn is how many seconds it still lasts, for a device whose clock
	// is wrong.
	ExpiresIn int `json:"expires_in,omitempty"`
}

// DevicePollInput is sent by the new device until it is approved or denied,
// and to cancel its request when the person backs out.
type DevicePollInput struct {
	Secret string `json:"secret"`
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
	ExpiresIn    int    `json:"expires_in,omitempty"` // DeviceRequestOutput's, for Token
	// Account is the account the device signed in to (Public mode), for it
	// to show, so a person sees at once if they joined someone else's.
	Account string `json:"account,omitempty"`
}

// DeviceCodeInput names a pending request by the code its device shows.
type DeviceCodeInput struct {
	Code string `json:"code"`
}

// PendingDevice is a device waiting for approval.
type PendingDevice struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Code      string `json:"code"`
	Kind      string `json:"kind"`            // DeviceKindPhone or DeviceKindBrowser
	Where     string `json:"where,omitempty"` // the address that asked
	CreatedAt int64  `json:"created_at"`
	Expires   int64  `json:"expires"`
}

// PendingDeviceList is every device waiting for approval.
type PendingDeviceList struct {
	Requests []PendingDevice `json:"requests"`
}

// TrustedDevice is an approved phone or browser (a client).
type TrustedDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"` // DeviceKindPhone, DeviceKindBrowser, or "" for devices approved before kinds

	CreatedAt  int64 `json:"created_at"`
	LastSeenAt int64 `json:"last_seen_at"`
	// EndRefused is SigninDevice's, for removing the device.
	EndRefused bool `json:"end_refused,omitempty"`
}

// TrustedDeviceList is the approved devices.
type TrustedDeviceList struct {
	Devices []TrustedDevice `json:"devices"`
}
