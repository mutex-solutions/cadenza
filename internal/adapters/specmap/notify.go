package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// DeviceToSpec converts the use case's Device to the contract's.
func DeviceToSpec(v notify.Device) spec.Device {
	return spec.Device(v)
}

// DeviceInputFromSpec converts the contract's DeviceInput to the use case's.
func DeviceInputFromSpec(v spec.DeviceInput) notify.DeviceInput {
	return notify.DeviceInput(v)
}

// DeviceListToSpec converts the use case's DeviceList to the contract's.
func DeviceListToSpec(v notify.DeviceList) spec.DeviceList {
	return spec.DeviceList{
		Devices: mapSlice(v.Devices, DeviceToSpec),
	}
}

// DeviceOutputToSpec converts the use case's DeviceOutput to the contract's.
func DeviceOutputToSpec(v notify.DeviceOutput) spec.DeviceOutput {
	return spec.DeviceOutput(v)
}

// NotificationEntryToSpec converts the use case's NotificationEntry to the contract's.
func NotificationEntryToSpec(v notify.NotificationEntry) spec.NotificationEntry {
	return spec.NotificationEntry(v)
}

// NotificationLogToSpec converts the use case's NotificationLog to the contract's.
func NotificationLogToSpec(v notify.NotificationLog) spec.NotificationLog {
	return spec.NotificationLog{
		Items: mapSlice(v.Items, NotificationEntryToSpec),
	}
}

// PushConfigToSpec converts the use case's PushConfig to the contract's.
func PushConfigToSpec(v notify.PushConfig) spec.PushConfig {
	return spec.PushConfig(v)
}

// NotificationSettingsToSpec converts the owner's notification choices to the contract's.
func NotificationSettingsToSpec(v notifydomain.Preferences) spec.NotificationSettings {
	return spec.NotificationSettings{Question: v.Question, Review: v.Review, Request: v.Request, Publish: v.Publish,
		Shows: v.Shows, ShowsRev: v.ShowsRev, PrivateTitles: v.PrivateTitles, Quiet: spec.QuietHours(v.Quiet)}
}

// NotificationSettingsFromSpec converts the contract's notification choices to the domain's.
func NotificationSettingsFromSpec(v spec.NotificationSettings) notifydomain.Preferences {
	return notifydomain.Preferences{Question: v.Question, Review: v.Review, Request: v.Request, Publish: v.Publish,
		Shows: v.Shows, PrivateTitles: v.PrivateTitles, Quiet: notifydomain.QuietHours(v.Quiet)}
}

// NotificationSettingsChangeFromSpec converts the contract's change of notification choices to the domain's.
func NotificationSettingsChangeFromSpec(v spec.NotificationSettingsChange) notifydomain.PreferencesChange {
	c := notifydomain.PreferencesChange{Question: v.Question, Review: v.Review, Request: v.Request, Publish: v.Publish,
		Shows: v.Shows, ShowsRev: v.ShowsRev, PrivateTitles: v.PrivateTitles}
	if v.Quiet != nil {
		c.Quiet = notifydomain.QuietHoursChange(*v.Quiet)
	}
	return c
}
