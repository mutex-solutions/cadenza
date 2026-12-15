package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// AccessLevelOutputFromSpec converts the contract's AccessLevelOutput to the use case's.
func AccessLevelOutputFromSpec(v spec.AccessLevelOutput) permission.AccessLevelOutput {
	return permission.AccessLevelOutput{
		Level:  v.Level,
		Grants: mapSlice(v.Grants, GrantFromSpec),
	}
}

// AccessLevelOutputToSpec converts the use case's AccessLevelOutput to the contract's.
func AccessLevelOutputToSpec(v permission.AccessLevelOutput) spec.AccessLevelOutput {
	return spec.AccessLevelOutput{
		Level:  v.Level,
		Grants: mapSlice(v.Grants, GrantToSpec),
	}
}

// AccessRequestFromSpec converts the contract's AccessRequest to the use case's.
func AccessRequestFromSpec(v spec.AccessRequest) permission.AccessRequest {
	return permission.AccessRequest(v)
}

// AccessRequestToSpec converts the use case's AccessRequest to the contract's.
func AccessRequestToSpec(v permission.AccessRequest) spec.AccessRequest {
	return spec.AccessRequest(v)
}

// AccessRequestListFromSpec converts the contract's AccessRequestList to the use case's.
func AccessRequestListFromSpec(v spec.AccessRequestList) permission.AccessRequestList {
	return permission.AccessRequestList{
		Requests: mapSlice(v.Requests, AccessRequestFromSpec),
	}
}

// AccessRequestListToSpec converts the use case's AccessRequestList to the contract's.
func AccessRequestListToSpec(v permission.AccessRequestList) spec.AccessRequestList {
	return spec.AccessRequestList{
		Requests: mapSlice(v.Requests, AccessRequestToSpec),
	}
}

// AccessSettingsFromSpec converts the contract's AccessSettings to the use case's.
func AccessSettingsFromSpec(v spec.AccessSettings) permission.AccessSettings {
	return permission.AccessSettings(v)
}

// AccessSettingsToSpec converts the use case's AccessSettings to the contract's.
func AccessSettingsToSpec(v permission.AccessSettings) spec.AccessSettings {
	return spec.AccessSettings(v)
}

// ArtifactAccessFromSpec converts the contract's ArtifactAccess to the use case's.
func ArtifactAccessFromSpec(v spec.ArtifactAccess) permission.ArtifactAccess {
	return permission.ArtifactAccess{
		ArtifactID: v.ArtifactID,
		Rule:       v.Rule,
		MachineID:  v.MachineID,
		Hidden:     v.Hidden,
		Grants:     mapSlice(v.Grants, GrantFromSpec),
	}
}

// ArtifactAccessToSpec converts the use case's ArtifactAccess to the contract's.
func ArtifactAccessToSpec(v permission.ArtifactAccess) spec.ArtifactAccess {
	return spec.ArtifactAccess{
		ArtifactID: v.ArtifactID,
		Rule:       v.Rule,
		MachineID:  v.MachineID,
		Hidden:     v.Hidden,
		Grants:     mapSlice(v.Grants, GrantToSpec),
	}
}

// ArtifactAccessInputFromSpec converts the contract's ArtifactAccessInput to the use case's.
func ArtifactAccessInputFromSpec(v spec.ArtifactAccessInput) permission.ArtifactAccessInput {
	return permission.ArtifactAccessInput(v)
}

// ArtifactAccessInputToSpec converts the use case's ArtifactAccessInput to the contract's.
func ArtifactAccessInputToSpec(v permission.ArtifactAccessInput) spec.ArtifactAccessInput {
	return spec.ArtifactAccessInput(v)
}

// GrantFromSpec converts the contract's Grant to the use case's.
func GrantFromSpec(v spec.Grant) permission.GrantView {
	return permission.GrantView(v)
}

// GrantToSpec converts the use case's Grant to the contract's.
func GrantToSpec(v permission.GrantView) spec.Grant {
	return spec.Grant(v)
}

// GrantInputFromSpec converts the contract's GrantInput to the use case's.
func GrantInputFromSpec(v spec.GrantInput) permission.GrantInput {
	return permission.GrantInput(v)
}

// GrantInputToSpec converts the use case's GrantInput to the contract's.
func GrantInputToSpec(v permission.GrantInput) spec.GrantInput {
	return spec.GrantInput(v)
}

// GrantListFromSpec converts the contract's GrantList to the use case's.
func GrantListFromSpec(v spec.GrantList) permission.GrantList {
	return permission.GrantList{
		Grants: mapSlice(v.Grants, GrantFromSpec),
	}
}

// GrantListToSpec converts the use case's GrantList to the contract's.
func GrantListToSpec(v permission.GrantList) spec.GrantList {
	return spec.GrantList{
		Grants: mapSlice(v.Grants, GrantToSpec),
	}
}

// GrantOutputFromSpec converts the contract's GrantOutput to the use case's.
func GrantOutputFromSpec(v spec.GrantOutput) permission.GrantOutput {
	return permission.GrantOutput(v)
}

// GrantOutputToSpec converts the use case's GrantOutput to the contract's.
func GrantOutputToSpec(v permission.GrantOutput) spec.GrantOutput {
	return spec.GrantOutput(v)
}

// MuteFromSpec converts the contract's Mute to the use case's.
func MuteFromSpec(v spec.Mute) permission.MuteView {
	return permission.MuteView(v)
}

// MuteToSpec converts the use case's Mute to the contract's.
func MuteToSpec(v permission.MuteView) spec.Mute {
	return spec.Mute(v)
}

// MuteInputFromSpec converts the contract's MuteInput to the use case's.
func MuteInputFromSpec(v spec.MuteInput) permission.MuteInput {
	return permission.MuteInput(v)
}

// MuteInputToSpec converts the use case's MuteInput to the contract's.
func MuteInputToSpec(v permission.MuteInput) spec.MuteInput {
	return spec.MuteInput(v)
}

// MuteListFromSpec converts the contract's MuteList to the use case's.
func MuteListFromSpec(v spec.MuteList) permission.MuteList {
	return permission.MuteList{
		Mutes: mapSlice(v.Mutes, MuteFromSpec),
	}
}

// MuteListToSpec converts the use case's MuteList to the contract's.
func MuteListToSpec(v permission.MuteList) spec.MuteList {
	return spec.MuteList{
		Mutes: mapSlice(v.Mutes, MuteToSpec),
	}
}

// OpenRequestOutputFromSpec converts the contract's OpenRequestOutput to the use case's.
func OpenRequestOutputFromSpec(v spec.OpenRequestOutput) permission.OpenRequestOutput {
	return permission.OpenRequestOutput(v)
}

// OpenRequestOutputToSpec converts the use case's OpenRequestOutput to the contract's.
func OpenRequestOutputToSpec(v permission.OpenRequestOutput) spec.OpenRequestOutput {
	return spec.OpenRequestOutput(v)
}
