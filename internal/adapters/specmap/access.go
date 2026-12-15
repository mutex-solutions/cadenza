package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// AppCodeInputFromSpec converts the contract's AppCodeInput to the use case's.
func AppCodeInputFromSpec(v spec.AppCodeInput) access.AppCodeInput {
	return access.AppCodeInput(v)
}

// AppCodeInputToSpec converts the use case's AppCodeInput to the contract's.
func AppCodeInputToSpec(v access.AppCodeInput) spec.AppCodeInput {
	return spec.AppCodeInput(v)
}

// AppCodeOutputFromSpec converts the contract's AppCodeOutput to the use case's.
func AppCodeOutputFromSpec(v spec.AppCodeOutput) access.AppCodeOutput {
	return access.AppCodeOutput(v)
}

// AppCodeOutputToSpec converts the use case's AppCodeOutput to the contract's.
func AppCodeOutputToSpec(v access.AppCodeOutput) spec.AppCodeOutput {
	return spec.AppCodeOutput(v)
}

// AppTokenInputFromSpec converts the contract's AppTokenInput to the use case's.
func AppTokenInputFromSpec(v spec.AppTokenInput) access.AppTokenInput {
	return access.AppTokenInput(v)
}

// AppTokenInputToSpec converts the use case's AppTokenInput to the contract's.
func AppTokenInputToSpec(v access.AppTokenInput) spec.AppTokenInput {
	return spec.AppTokenInput(v)
}

// AppTokenOutputFromSpec converts the contract's AppTokenOutput to the use case's.
func AppTokenOutputFromSpec(v spec.AppTokenOutput) access.AppTokenOutput {
	return access.AppTokenOutput(v)
}

// AppTokenOutputToSpec converts the use case's AppTokenOutput to the contract's.
func AppTokenOutputToSpec(v access.AppTokenOutput) spec.AppTokenOutput {
	return spec.AppTokenOutput(v)
}

// CeremonyInputFromSpec converts the contract's CeremonyInput to the use case's.
func CeremonyInputFromSpec(v spec.CeremonyInput) access.CeremonyInput {
	return access.CeremonyInput(v)
}

// CeremonyInputToSpec converts the use case's CeremonyInput to the contract's.
func CeremonyInputToSpec(v access.CeremonyInput) spec.CeremonyInput {
	return spec.CeremonyInput(v)
}

// CeremonyOutputFromSpec converts the contract's CeremonyOutput to the use case's.
func CeremonyOutputFromSpec(v spec.CeremonyOutput) access.CeremonyOutput {
	return access.CeremonyOutput(v)
}

// CeremonyOutputToSpec converts the use case's CeremonyOutput to the contract's.
func CeremonyOutputToSpec(v access.CeremonyOutput) spec.CeremonyOutput {
	return spec.CeremonyOutput(v)
}

// DevicePollOutputFromSpec converts the contract's DevicePollOutput to the use case's.
func DevicePollOutputFromSpec(v spec.DevicePollOutput) access.DevicePollOutput {
	return access.DevicePollOutput(v)
}

// DevicePollOutputToSpec converts the use case's DevicePollOutput to the contract's.
func DevicePollOutputToSpec(v access.DevicePollOutput) spec.DevicePollOutput {
	return spec.DevicePollOutput(v)
}

// DeviceRequestOutputFromSpec converts the contract's DeviceRequestOutput to the use case's.
func DeviceRequestOutputFromSpec(v spec.DeviceRequestOutput) access.DeviceRequestOutput {
	return access.DeviceRequestOutput(v)
}

// DeviceRequestOutputToSpec converts the use case's DeviceRequestOutput to the contract's.
func DeviceRequestOutputToSpec(v access.DeviceRequestOutput) spec.DeviceRequestOutput {
	return spec.DeviceRequestOutput(v)
}

// MachineFromSpec converts the contract's Machine to the use case's.
func MachineFromSpec(v spec.Machine) access.Machine {
	return access.Machine(v)
}

// MachineToSpec converts the use case's Machine to the contract's.
func MachineToSpec(v access.Machine) spec.Machine {
	return spec.Machine(v)
}

// MachineListFromSpec converts the contract's MachineList to the use case's.
func MachineListFromSpec(v spec.MachineList) access.MachineList {
	return access.MachineList{
		Machines: mapSlice(v.Machines, MachineFromSpec),
	}
}

// MachineListToSpec converts the use case's MachineList to the contract's.
func MachineListToSpec(v access.MachineList) spec.MachineList {
	return spec.MachineList{
		Machines: mapSlice(v.Machines, MachineToSpec),
	}
}

// PairApproveOutputFromSpec converts the contract's PairApproveOutput to the use case's.
func PairApproveOutputFromSpec(v spec.PairApproveOutput) access.PairApproveOutput {
	return access.PairApproveOutput(v)
}

// PairApproveOutputToSpec converts the use case's PairApproveOutput to the contract's.
func PairApproveOutputToSpec(v access.PairApproveOutput) spec.PairApproveOutput {
	return spec.PairApproveOutput(v)
}

// PairPollOutputFromSpec converts the contract's PairPollOutput to the use case's.
func PairPollOutputFromSpec(v spec.PairPollOutput) access.PairPollOutput {
	return access.PairPollOutput(v)
}

// PairPollOutputToSpec converts the use case's PairPollOutput to the contract's.
func PairPollOutputToSpec(v access.PairPollOutput) spec.PairPollOutput {
	return spec.PairPollOutput(v)
}

// PairStartOutputFromSpec converts the contract's PairStartOutput to the use case's.
func PairStartOutputFromSpec(v spec.PairStartOutput) access.PairStartOutput {
	return access.PairStartOutput(v)
}

// PairStartOutputToSpec converts the use case's PairStartOutput to the contract's.
func PairStartOutputToSpec(v access.PairStartOutput) spec.PairStartOutput {
	return spec.PairStartOutput(v)
}

// PasskeyAddedFromSpec converts the contract's PasskeyAdded to the use case's.
func PasskeyAddedFromSpec(v spec.PasskeyAdded) access.PasskeyAdded {
	return access.PasskeyAdded{
		Passkey:       PasskeyViewFromSpec(v.Passkey),
		RecoveryCodes: v.RecoveryCodes,
	}
}

// PasskeyAddedToSpec converts the use case's PasskeyAdded to the contract's.
func PasskeyAddedToSpec(v access.PasskeyAdded) spec.PasskeyAdded {
	return spec.PasskeyAdded{
		Passkey:       PasskeyViewToSpec(v.Passkey),
		RecoveryCodes: v.RecoveryCodes,
	}
}

// PasskeyListFromSpec converts the contract's PasskeyList to the use case's.
func PasskeyListFromSpec(v spec.PasskeyList) access.PasskeyList {
	return access.PasskeyList{
		Passkeys: mapSlice(v.Passkeys, PasskeyViewFromSpec),
	}
}

// PasskeyListToSpec converts the use case's PasskeyList to the contract's.
func PasskeyListToSpec(v access.PasskeyList) spec.PasskeyList {
	return spec.PasskeyList{
		Passkeys: mapSlice(v.Passkeys, PasskeyViewToSpec),
	}
}

// PasskeyViewFromSpec converts the contract's PasskeyView to the use case's.
func PasskeyViewFromSpec(v spec.PasskeyView) access.PasskeyView {
	return access.PasskeyView(v)
}

// PasskeyViewToSpec converts the use case's PasskeyView to the contract's.
func PasskeyViewToSpec(v access.PasskeyView) spec.PasskeyView {
	return spec.PasskeyView(v)
}

// PendingDeviceFromSpec converts the contract's PendingDevice to the use case's.
func PendingDeviceFromSpec(v spec.PendingDevice) access.PendingDevice {
	return access.PendingDevice(v)
}

// PendingDeviceToSpec converts the use case's PendingDevice to the contract's.
func PendingDeviceToSpec(v access.PendingDevice) spec.PendingDevice {
	return spec.PendingDevice(v)
}

// PendingDeviceListFromSpec converts the contract's PendingDeviceList to the use case's.
func PendingDeviceListFromSpec(v spec.PendingDeviceList) access.PendingDeviceList {
	return access.PendingDeviceList{
		Requests: mapSlice(v.Requests, PendingDeviceFromSpec),
	}
}

// PendingDeviceListToSpec converts the use case's PendingDeviceList to the contract's.
func PendingDeviceListToSpec(v access.PendingDeviceList) spec.PendingDeviceList {
	return spec.PendingDeviceList{
		Requests: mapSlice(v.Requests, PendingDeviceToSpec),
	}
}

// RecoveryCodesFromSpec converts the contract's RecoveryCodes to the use case's.
func RecoveryCodesFromSpec(v spec.RecoveryCodes) access.RecoveryCodes {
	return access.RecoveryCodes(v)
}

// RecoveryCodesToSpec converts the use case's RecoveryCodes to the contract's.
func RecoveryCodesToSpec(v access.RecoveryCodes) spec.RecoveryCodes {
	return spec.RecoveryCodes(v)
}

// SSOButtonFromSpec converts the contract's SSOButton to the use case's.
func SSOButtonFromSpec(v spec.SSOButton) access.SSOButton {
	return access.SSOButton(v)
}

// SSOButtonToSpec converts the use case's SSOButton to the contract's.
func SSOButtonToSpec(v access.SSOButton) spec.SSOButton {
	return spec.SSOButton(v)
}

// SSOSettingsFromSpec converts the contract's SSOSettings to the use case's.
func SSOSettingsFromSpec(v spec.SSOSettings) access.SSOSettingsView {
	return access.SSOSettingsView(v)
}

// SSOSettingsToSpec converts the use case's SSOSettings to the contract's.
func SSOSettingsToSpec(v access.SSOSettingsView) spec.SSOSettings {
	return spec.SSOSettings(v)
}

// SSOStartInputFromSpec converts the contract's SSOStartInput to the use case's.
func SSOStartInputFromSpec(v spec.SSOStartInput) access.SSOStartInput {
	return access.SSOStartInput(v)
}

// SSOStartInputToSpec converts the use case's SSOStartInput to the contract's.
func SSOStartInputToSpec(v access.SSOStartInput) spec.SSOStartInput {
	return spec.SSOStartInput(v)
}

// SSOStartOutputFromSpec converts the contract's SSOStartOutput to the use case's.
func SSOStartOutputFromSpec(v spec.SSOStartOutput) access.SSOStartOutput {
	return access.SSOStartOutput(v)
}

// SSOStartOutputToSpec converts the use case's SSOStartOutput to the contract's.
func SSOStartOutputToSpec(v access.SSOStartOutput) spec.SSOStartOutput {
	return spec.SSOStartOutput(v)
}

// SecurityEntryFromSpec converts the contract's SecurityEntry to the use case's.
func SecurityEntryFromSpec(v spec.SecurityEntry) access.SecurityEntryView {
	return access.SecurityEntryView(v)
}

// SecurityEntryToSpec converts the use case's SecurityEntry to the contract's.
func SecurityEntryToSpec(v access.SecurityEntryView) spec.SecurityEntry {
	return spec.SecurityEntry(v)
}

// SecurityLogFromSpec converts the contract's SecurityLog to the use case's.
func SecurityLogFromSpec(v spec.SecurityLog) access.SecurityLog {
	return access.SecurityLog{
		Entries: mapSlice(v.Entries, SecurityEntryFromSpec),
	}
}

// SecurityLogToSpec converts the use case's SecurityLog to the contract's.
func SecurityLogToSpec(v access.SecurityLog) spec.SecurityLog {
	return spec.SecurityLog{
		Entries: mapSlice(v.Entries, SecurityEntryToSpec),
	}
}

// SessionFromSpec converts the contract's Session to the use case's.
func SessionFromSpec(v spec.Session) access.Session {
	return access.Session(v)
}

// SessionToSpec converts the use case's Session to the contract's.
func SessionToSpec(v access.Session) spec.Session {
	return spec.Session(v)
}

// SessionKeyInputFromSpec converts the contract's SessionKeyInput to the use case's.
func SessionKeyInputFromSpec(v spec.SessionKeyInput) access.SessionKeyInput {
	return access.SessionKeyInput(v)
}

// SessionKeyInputToSpec converts the use case's SessionKeyInput to the contract's.
func SessionKeyInputToSpec(v access.SessionKeyInput) spec.SessionKeyInput {
	return spec.SessionKeyInput(v)
}

// SessionKeyOutputFromSpec converts the contract's SessionKeyOutput to the use case's.
func SessionKeyOutputFromSpec(v spec.SessionKeyOutput) access.SessionKeyOutput {
	return access.SessionKeyOutput(v)
}

// SessionKeyOutputToSpec converts the use case's SessionKeyOutput to the contract's.
func SessionKeyOutputToSpec(v access.SessionKeyOutput) spec.SessionKeyOutput {
	return spec.SessionKeyOutput(v)
}

// SessionListFromSpec converts the contract's SessionList to the use case's.
func SessionListFromSpec(v spec.SessionList) access.SessionList {
	return access.SessionList{
		Sessions: mapSlice(v.Sessions, SessionFromSpec),
	}
}

// SessionListToSpec converts the use case's SessionList to the contract's.
func SessionListToSpec(v access.SessionList) spec.SessionList {
	return spec.SessionList{
		Sessions: mapSlice(v.Sessions, SessionToSpec),
	}
}

// SigninDeviceFromSpec converts the contract's SigninDevice to the use case's.
func SigninDeviceFromSpec(v spec.SigninDevice) access.SigninDevice {
	return access.SigninDevice(v)
}

// SigninDeviceToSpec converts the use case's SigninDevice to the contract's.
func SigninDeviceToSpec(v access.SigninDevice) spec.SigninDevice {
	return spec.SigninDevice(v)
}

// SigninDeviceListFromSpec converts the contract's SigninDeviceList to the use case's.
func SigninDeviceListFromSpec(v spec.SigninDeviceList) access.SigninDeviceList {
	return access.SigninDeviceList{
		Devices: mapSlice(v.Devices, SigninDeviceFromSpec),
	}
}

// SigninDeviceListToSpec converts the use case's SigninDeviceList to the contract's.
func SigninDeviceListToSpec(v access.SigninDeviceList) spec.SigninDeviceList {
	return spec.SigninDeviceList{
		Devices: mapSlice(v.Devices, SigninDeviceToSpec),
	}
}

// SigninMethodsFromSpec converts the contract's SigninMethods to the use case's.
func SigninMethodsFromSpec(v spec.SigninMethods) access.SigninMethods {
	return access.SigninMethods{
		Passkey:   v.Passkey,
		EmailLink: v.EmailLink,
		Password:  v.Password,
		SSO:       mapPtr(v.SSO, SSOButtonFromSpec),
		SSOOnly:   v.SSOOnly,
	}
}

// SigninMethodsToSpec converts the use case's SigninMethods to the contract's.
func SigninMethodsToSpec(v access.SigninMethods) spec.SigninMethods {
	return spec.SigninMethods{
		Passkey:   v.Passkey,
		EmailLink: v.EmailLink,
		Password:  v.Password,
		SSO:       mapPtr(v.SSO, SSOButtonToSpec),
		SSOOnly:   v.SSOOnly,
	}
}

// SigninOutputFromSpec converts the contract's SigninOutput to the use case's.
func SigninOutputFromSpec(v spec.SigninOutput) access.SigninOutput {
	return access.SigninOutput(v)
}

// SigninOutputToSpec converts the use case's SigninOutput to the contract's.
func SigninOutputToSpec(v access.SigninOutput) spec.SigninOutput {
	return spec.SigninOutput(v)
}

// SigninSettingsFromSpec converts the contract's SigninSettings to the use case's.
func SigninSettingsFromSpec(v spec.SigninSettings) access.SigninSettings {
	return access.SigninSettings{
		Passkey:     v.Passkey,
		EmailLink:   v.EmailLink,
		Password:    v.Password,
		SSO:         mapPtr(v.SSO, SSOSettingsFromSpec),
		MailReady:   v.MailReady,
		RedirectURI: v.RedirectURI,
	}
}

// SigninSettingsToSpec converts the use case's SigninSettings to the contract's.
func SigninSettingsToSpec(v access.SigninSettings) spec.SigninSettings {
	return spec.SigninSettings{
		Passkey:     v.Passkey,
		EmailLink:   v.EmailLink,
		Password:    v.Password,
		SSO:         mapPtr(v.SSO, SSOSettingsToSpec),
		MailReady:   v.MailReady,
		RedirectURI: v.RedirectURI,
	}
}

// TrustedDeviceFromSpec converts the contract's TrustedDevice to the use case's.
func TrustedDeviceFromSpec(v spec.TrustedDevice) access.TrustedDeviceView {
	return access.TrustedDeviceView(v)
}

// TrustedDeviceToSpec converts the use case's TrustedDevice to the contract's.
func TrustedDeviceToSpec(v access.TrustedDeviceView) spec.TrustedDevice {
	return spec.TrustedDevice(v)
}

// TrustedDeviceListFromSpec converts the contract's TrustedDeviceList to the use case's.
func TrustedDeviceListFromSpec(v spec.TrustedDeviceList) access.TrustedDeviceList {
	return access.TrustedDeviceList{
		Devices: mapSlice(v.Devices, TrustedDeviceFromSpec),
	}
}

// TrustedDeviceListToSpec converts the use case's TrustedDeviceList to the contract's.
func TrustedDeviceListToSpec(v access.TrustedDeviceList) spec.TrustedDeviceList {
	return spec.TrustedDeviceList{
		Devices: mapSlice(v.Devices, TrustedDeviceToSpec),
	}
}
