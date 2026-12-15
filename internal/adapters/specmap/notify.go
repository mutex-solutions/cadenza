package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// DeviceFromSpec converts the contract's Device to the use case's.
func DeviceFromSpec(v spec.Device) notify.Device {
	return notify.Device(v)
}

// DeviceToSpec converts the use case's Device to the contract's.
func DeviceToSpec(v notify.Device) spec.Device {
	return spec.Device(v)
}

// DeviceInputFromSpec converts the contract's DeviceInput to the use case's.
func DeviceInputFromSpec(v spec.DeviceInput) notify.DeviceInput {
	return notify.DeviceInput(v)
}

// DeviceInputToSpec converts the use case's DeviceInput to the contract's.
func DeviceInputToSpec(v notify.DeviceInput) spec.DeviceInput {
	return spec.DeviceInput(v)
}

// DeviceListFromSpec converts the contract's DeviceList to the use case's.
func DeviceListFromSpec(v spec.DeviceList) notify.DeviceList {
	return notify.DeviceList{
		Devices: mapSlice(v.Devices, DeviceFromSpec),
	}
}

// DeviceListToSpec converts the use case's DeviceList to the contract's.
func DeviceListToSpec(v notify.DeviceList) spec.DeviceList {
	return spec.DeviceList{
		Devices: mapSlice(v.Devices, DeviceToSpec),
	}
}

// DeviceOutputFromSpec converts the contract's DeviceOutput to the use case's.
func DeviceOutputFromSpec(v spec.DeviceOutput) notify.DeviceOutput {
	return notify.DeviceOutput(v)
}

// DeviceOutputToSpec converts the use case's DeviceOutput to the contract's.
func DeviceOutputToSpec(v notify.DeviceOutput) spec.DeviceOutput {
	return spec.DeviceOutput(v)
}

// NotificationEntryFromSpec converts the contract's NotificationEntry to the use case's.
func NotificationEntryFromSpec(v spec.NotificationEntry) notify.NotificationEntry {
	return notify.NotificationEntry(v)
}

// NotificationEntryToSpec converts the use case's NotificationEntry to the contract's.
func NotificationEntryToSpec(v notify.NotificationEntry) spec.NotificationEntry {
	return spec.NotificationEntry(v)
}

// NotificationLogFromSpec converts the contract's NotificationLog to the use case's.
func NotificationLogFromSpec(v spec.NotificationLog) notify.NotificationLog {
	return notify.NotificationLog{
		Items: mapSlice(v.Items, NotificationEntryFromSpec),
	}
}

// NotificationLogToSpec converts the use case's NotificationLog to the contract's.
func NotificationLogToSpec(v notify.NotificationLog) spec.NotificationLog {
	return spec.NotificationLog{
		Items: mapSlice(v.Items, NotificationEntryToSpec),
	}
}

// PushConfigFromSpec converts the contract's PushConfig to the use case's.
func PushConfigFromSpec(v spec.PushConfig) notify.PushConfig {
	return notify.PushConfig(v)
}

// PushConfigToSpec converts the use case's PushConfig to the contract's.
func PushConfigToSpec(v notify.PushConfig) spec.PushConfig {
	return spec.PushConfig(v)
}
