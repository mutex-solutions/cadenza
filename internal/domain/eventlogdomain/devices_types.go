package eventlogdomain

// EventDeviceChanged is sent when a device asked to connect, was approved,
// denied or removed. The app refreshes its device list and pending requests.
const EventDeviceChanged = "device.changed"
