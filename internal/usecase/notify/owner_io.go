package notify

import (
	"encoding/json"
)

// DeviceInput registers a phone or browser that receives notifications.
type DeviceInput struct {
	Provider string          `json:"provider"` // webpush, expo, fcm
	Token    json.RawMessage `json:"token"`    // provider specific: web push subscription JSON, Expo token string, FCM token
	Name     string          `json:"name"`
}

// DeviceOutput is the device just registered.
type DeviceOutput struct {
	DeviceID string `json:"device_id"`
}

// Device is a registered phone or browser, without its token.
type Device struct {
	ID        string `json:"id"`
	Provider  string `json:"provider"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"created_at"`
	LastOKAt  int64  `json:"last_ok_at"`
}

// DeviceList is the owner's registered devices.
type DeviceList struct {
	Devices []Device `json:"devices"`
}

// PushConfig tells the apps which push providers the server can use.
type PushConfig struct {
	Providers      []string `json:"providers"`
	VAPIDPublicKey string   `json:"vapid_public_key,omitempty"`
}

// NotificationLog is the most recent notifications sent.
type NotificationLog struct {
	Items []NotificationEntry `json:"items"`
}

// NotificationEntry is one notification sent, or tried, to one device.
type NotificationEntry struct {
	ID        string `json:"id"`
	Device    string `json:"device"`
	Provider  string `json:"provider"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Status    string `json:"status"` // sent, failed
	Error     string `json:"error,omitempty"`
	CreatedAt int64  `json:"created_at"`
}
