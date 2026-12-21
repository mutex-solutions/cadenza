package spec

// In Local mode (ModeLocal, account.go) each new phone or browser is
// approved once.

// EventDeviceChanged is sent when a device asked to connect, was approved,
// denied or removed. The app refreshes its device list and pending requests.
const EventDeviceChanged = "device.changed"

// DeviceRequestInput is a new phone or browser asking to connect. No
// credentials needed; it shows the returned code to the person holding it.
type DeviceRequestInput struct {
	Name string `json:"name"`           // e.g. "Pixel 9 (Chrome)"; the owner sees it before approving
	Kind string `json:"kind,omitempty"` // DeviceKindPhone or DeviceKindBrowser; Settings groups Clients by it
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
}

// DevicePollInput is sent by the new device until it is approved or denied.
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
// once, on the first poll after approval; browsers also get the cookie.
type DevicePollOutput struct {
	Status   string `json:"status"`
	DeviceID string `json:"device_id,omitempty"`
	Token    string `json:"token,omitempty"`
	Expires  int64  `json:"expires,omitempty"`
}

// DeviceCodeInput names a pending request by the code its device shows.
type DeviceCodeInput struct {
	Code string `json:"code"`
}

// PendingDevice is a device waiting for approval.
type PendingDevice struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"` // DeviceKindPhone, DeviceKindBrowser, or "" when unknown
	Code      string `json:"code"`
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
}

// TrustedDeviceList is the approved devices.
type TrustedDeviceList struct {
	Devices []TrustedDevice `json:"devices"`
}
