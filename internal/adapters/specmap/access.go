package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// AppCodeInputFromSpec converts the contract's AppCodeInput to the use case's.
func AppCodeInputFromSpec(v spec.AppCodeInput) access.AppCodeInput {
	return access.AppCodeInput(v)
}

// AppCodeOutputToSpec converts the use case's AppCodeOutput to the contract's.
func AppCodeOutputToSpec(v access.AppCodeOutput) spec.AppCodeOutput {
	return spec.AppCodeOutput(v)
}

// AppTokenInputFromSpec converts the contract's AppTokenInput to the use case's.
func AppTokenInputFromSpec(v spec.AppTokenInput) access.AppTokenInput {
	return access.AppTokenInput(v)
}

// AppTokenOutputToSpec converts the use case's AppTokenOutput to the contract's.
func AppTokenOutputToSpec(v access.AppTokenOutput) spec.AppTokenOutput {
	return spec.AppTokenOutput(v)
}

// EmailCodeSentToSpec converts the use case's EmailCodeSent to the contract's.
func EmailCodeSentToSpec(v access.EmailCodeSent) spec.EmailCodeSent {
	return spec.EmailCodeSent(v)
}

// CeremonyInputFromSpec converts the contract's CeremonyInput to the use case's.
func CeremonyInputFromSpec(v spec.CeremonyInput) access.CeremonyInput {
	return access.CeremonyInput(v)
}

// CeremonyOutputToSpec converts the use case's CeremonyOutput to the contract's.
func CeremonyOutputToSpec(v access.CeremonyOutput) spec.CeremonyOutput {
	return spec.CeremonyOutput(v)
}

// DevicePollOutputToSpec converts the use case's DevicePollOutput to the contract's.
func DevicePollOutputToSpec(v access.DevicePollOutput) spec.DevicePollOutput {
	return spec.DevicePollOutput(v)
}

// DeviceRequestOutputToSpec converts the use case's DeviceRequestOutput to the contract's.
func DeviceRequestOutputToSpec(v access.DeviceRequestOutput) spec.DeviceRequestOutput {
	return spec.DeviceRequestOutput(v)
}

// MachineToSpec converts the use case's Machine to the contract's.
func MachineToSpec(v access.Machine) spec.Machine {
	return spec.Machine(v)
}

// MachineListToSpec converts the use case's MachineList to the contract's.
func MachineListToSpec(v access.MachineList) spec.MachineList {
	return spec.MachineList{
		Machines: mapSlice(v.Machines, MachineToSpec),
	}
}

// PairApproveOutputToSpec converts the use case's PairApproveOutput to the contract's.
func PairApproveOutputToSpec(v access.PairApproveOutput) spec.PairApproveOutput {
	return spec.PairApproveOutput(v)
}

// PairPollOutputToSpec converts the use case's PairPollOutput to the contract's.
func PairPollOutputToSpec(v access.PairPollOutput) spec.PairPollOutput {
	return spec.PairPollOutput(v)
}

// PendingPairingToSpec converts the use case's PendingPairing to the contract's.
func PendingPairingToSpec(v access.PendingPairing) spec.PendingPairing {
	return spec.PendingPairing(v)
}

// PendingPairingListToSpec converts the use case's PendingPairingList to the contract's.
func PendingPairingListToSpec(v access.PendingPairingList) spec.PendingPairingList {
	return spec.PendingPairingList{
		Pending: mapSlice(v.Pending, PendingPairingToSpec),
	}
}

// PairStartOutputToSpec converts the use case's PairStartOutput to the contract's.
func PairStartOutputToSpec(v access.PairStartOutput) spec.PairStartOutput {
	return spec.PairStartOutput(v)
}

// PasskeyAddedToSpec converts the use case's PasskeyAdded to the contract's.
func PasskeyAddedToSpec(v access.PasskeyAdded) spec.PasskeyAdded {
	return spec.PasskeyAdded{
		Passkey:       PasskeyViewToSpec(v.Passkey),
		RecoveryCodes: v.RecoveryCodes,
	}
}

// PasskeyListToSpec converts the use case's PasskeyList to the contract's.
func PasskeyListToSpec(v access.PasskeyList) spec.PasskeyList {
	return spec.PasskeyList{
		OldRecoveryCodes: v.OldRecoveryCodes,
		Passkeys:         mapSlice(v.Passkeys, PasskeyViewToSpec),
		SSO:              (*spec.CompanyAccount)(v.SSO),
	}
}

// PasskeyViewToSpec converts the use case's PasskeyView to the contract's.
func PasskeyViewToSpec(v access.PasskeyView) spec.PasskeyView {
	return spec.PasskeyView(v)
}

// PendingDeviceToSpec converts the use case's PendingDevice to the contract's.
func PendingDeviceToSpec(v access.PendingDevice) spec.PendingDevice {
	return spec.PendingDevice(v)
}

// PendingDeviceListToSpec converts the use case's PendingDeviceList to the contract's.
func PendingDeviceListToSpec(v access.PendingDeviceList) spec.PendingDeviceList {
	return spec.PendingDeviceList{
		Requests: mapSlice(v.Requests, PendingDeviceToSpec),
	}
}

// RecoveryCodesToSpec converts the use case's RecoveryCodes to the contract's.
func RecoveryCodesToSpec(v access.RecoveryCodes) spec.RecoveryCodes {
	return spec.RecoveryCodes(v)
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

// SSOStartOutputToSpec converts the use case's SSOStartOutput to the contract's.
func SSOStartOutputToSpec(v access.SSOStartOutput) spec.SSOStartOutput {
	return spec.SSOStartOutput(v)
}

// SecurityEntryToSpec converts the use case's SecurityEntry to the contract's.
func SecurityEntryToSpec(v access.SecurityEntryView) spec.SecurityEntry {
	return spec.SecurityEntry(v)
}

// SecurityLogToSpec converts the use case's SecurityLog to the contract's.
func SecurityLogToSpec(v access.SecurityLog) spec.SecurityLog {
	return spec.SecurityLog{
		Entries: mapSlice(v.Entries, SecurityEntryToSpec),
	}
}

// SessionToSpec converts the use case's Session to the contract's.
func SessionToSpec(v access.Session) spec.Session {
	return spec.Session(v)
}

// SessionKeyInputFromSpec converts the contract's SessionKeyInput to the use case's.
func SessionKeyInputFromSpec(v spec.SessionKeyInput) access.SessionKeyInput {
	return access.SessionKeyInput(v)
}

// SessionKeyOutputToSpec converts the use case's SessionKeyOutput to the contract's.
func SessionKeyOutputToSpec(v access.SessionKeyOutput) spec.SessionKeyOutput {
	return spec.SessionKeyOutput(v)
}

// SessionListToSpec converts the use case's SessionList to the contract's.
func SessionListToSpec(v access.SessionList) spec.SessionList {
	return spec.SessionList{
		Sessions: mapSlice(v.Sessions, SessionToSpec),
	}
}

// SigninDeviceToSpec converts the use case's SigninDevice to the contract's.
func SigninDeviceToSpec(v access.SigninDevice) spec.SigninDevice {
	return spec.SigninDevice(v)
}

// SigninDeviceListToSpec converts the use case's SigninDeviceList to the contract's.
func SigninDeviceListToSpec(v access.SigninDeviceList) spec.SigninDeviceList {
	return spec.SigninDeviceList{
		Devices:          mapSlice(v.Devices, SigninDeviceToSpec),
		EndOthersRefused: v.EndOthersRefused,
	}
}

// SigninMethodsToSpec converts the use case's SigninMethods to the contract's.
func SigninMethodsToSpec(v access.SigninMethods) spec.SigninMethods {
	return spec.SigninMethods{
		Passkey:   v.Passkey,
		EmailLink: v.EmailLink,
		EmailCode: v.EmailCode,
		Password:  v.Password,
		SSO:       mapPtr(v.SSO, SSOButtonToSpec),
		SSOOnly:   v.SSOOnly,
	}
}

// SigninOutputToSpec converts the use case's SigninOutput to the contract's.
func SigninOutputToSpec(v access.SigninOutput) spec.SigninOutput {
	return spec.SigninOutput(v)
}

// SigninSettingsFromSpec converts the contract's SigninSettings to the use case's.
func SigninSettingsFromSpec(v spec.SigninSettings) access.SigninSettings {
	return access.SigninSettings{
		Passkey:           v.Passkey,
		EmailLink:         v.EmailLink,
		Password:          v.Password,
		SSO:               mapPtr(v.SSO, SSOSettingsFromSpec),
		MailReady:         v.MailReady,
		RedirectURI:       v.RedirectURI,
		OwnerPassword:     v.OwnerPassword,
		OwnerPasswordOnly: v.OwnerPasswordOnly,
	}
}

// SigninSettingsChangeFromSpec converts the contract's SigninSettingsChange to the use case's.
func SigninSettingsChangeFromSpec(v spec.SigninSettingsChange) access.SigninSettingsChange {
	return access.SigninSettingsChange{Passkey: v.Passkey, EmailLink: v.EmailLink, Password: v.Password, SSO: mapPtr(v.SSO, SSOSettingsFromSpec),
		SSOChange: (*access.SSOSettingsChange)(v.SSOChange)}
}

// SigninSettingsToSpec converts the use case's SigninSettings to the contract's.
func SigninSettingsToSpec(v access.SigninSettings) spec.SigninSettings {
	return spec.SigninSettings{
		HomePassword: v.HomePassword, HomePasswordLocked: v.HomePasswordLocked, HomePasswordBlocked: v.HomePasswordBlocked,
		Passkey:           v.Passkey,
		EmailLink:         v.EmailLink,
		Password:          v.Password,
		SSO:               mapPtr(v.SSO, SSOSettingsToSpec),
		MailReady:         v.MailReady,
		RedirectURI:       v.RedirectURI,
		OwnerPassword:     v.OwnerPassword,
		OwnerPasswordOnly: v.OwnerPasswordOnly,
	}
}

// TrustedDeviceToSpec converts the use case's TrustedDevice to the contract's.
func TrustedDeviceToSpec(v access.TrustedDeviceView) spec.TrustedDevice {
	return spec.TrustedDevice(v)
}

// TrustedDeviceListToSpec converts the use case's TrustedDeviceList to the contract's.
func TrustedDeviceListToSpec(v access.TrustedDeviceList) spec.TrustedDeviceList {
	return spec.TrustedDeviceList{
		Devices: mapSlice(v.Devices, TrustedDeviceToSpec),
	}
}

// Signup converts the sign-in use case's sign-up mode to the contract's.
func Signup(mode string) string {
	if mode == access.SignupOpen {
		return spec.SignupOpen
	}
	return spec.SignupInvite
}

// SigninMethodNames lists the sign-in methods offered: passkey, email, password and sso.
func SigninMethodNames(m access.SigninMethods) []string {
	out := []string{}
	for _, x := range []struct {
		on   bool
		name string
	}{{m.Passkey, "passkey"}, {m.EmailLink, "email"}, {m.Password, "password"}, {m.SSO != nil, "sso"}} {
		if x.on {
			out = append(out, x.name)
		}
	}
	return out
}
