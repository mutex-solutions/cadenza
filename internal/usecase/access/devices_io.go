package access

// DeviceRequestOutput is the code the new device shows, and the secret it
// keeps to collect its sign-in once approved.
type DeviceRequestOutput struct {
	RequestID string `json:"request_id"`
	Code      string `json:"code"`   // shown on the new device, typed or confirmed on a trusted one, e.g. "KQ7-4XM"
	Secret    string `json:"secret"` // proves this device asked; never shown
	Expires   int64  `json:"expires"`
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

// PendingDevice is a device waiting for approval.
type PendingDevice struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Code      string `json:"code"`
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
}

// TrustedDeviceList is the approved devices.
type TrustedDeviceList struct {
	Devices []TrustedDeviceView `json:"devices"`
}
