package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// AccessLevelOutputToSpec converts the use case's AccessLevelOutput to the contract's.
func AccessLevelOutputToSpec(v permission.AccessLevelOutput) spec.AccessLevelOutput {
	return spec.AccessLevelOutput{
		Level:  v.Level,
		Grants: mapSlice(v.Grants, GrantToSpec),
	}
}

// AccessRequestToSpec converts the use case's AccessRequest to the contract's.
func AccessRequestToSpec(v permission.AccessRequest) spec.AccessRequest {
	return spec.AccessRequest(v)
}

// AccessRequestListToSpec converts the use case's AccessRequestList to the contract's.
func AccessRequestListToSpec(v permission.AccessRequestList) spec.AccessRequestList {
	return spec.AccessRequestList{
		Requests: mapSlice(v.Requests, AccessRequestToSpec),
	}
}

// AccessSettingsToSpec converts the use case's AccessSettings to the contract's.
func AccessSettingsToSpec(v permission.AccessSettings) spec.AccessSettings {
	return spec.AccessSettings(v)
}

// ArtifactAccessToSpec converts the use case's ArtifactAccess to the contract's.
func ArtifactAccessToSpec(v library.ArtifactAccess) spec.ArtifactAccess {
	return spec.ArtifactAccess{
		Maker:       mapPtr(v.Maker, AgentRefToSpec),
		Editors:     mapSlice(v.Editors, editorToSpec),
		ArtifactID:  v.ArtifactID,
		Rule:        v.Rule,
		MachineID:   v.MachineID,
		Hidden:      v.Hidden,
		Grants:      mapSlice(v.Grants, GrantToSpec),
		Readers:     v.Readers,
		AllAgents:   v.AllAgents,
		Unpublished: v.Unpublished,
	}
}

// ArtifactAccessInputFromSpec converts the contract's ArtifactAccessInput to the use case's.
func ArtifactAccessInputFromSpec(v spec.ArtifactAccessInput) permission.ArtifactAccessInput {
	return permission.ArtifactAccessInput(v)
}

// GrantToSpec converts the use case's Grant to the contract's.
func GrantToSpec(v permission.GrantView) spec.Grant {
	return spec.Grant(v)
}

// GrantInputFromSpec converts the contract's GrantInput to the use case's.
func GrantInputFromSpec(v spec.GrantInput) permission.GrantInput {
	return permission.GrantInput(v)
}

// GrantEditInputFromSpec converts the contract's GrantEditInput to the use case's.
func GrantEditInputFromSpec(v spec.GrantEditInput) permission.GrantEditInput {
	return permission.GrantEditInput(v)
}

// GrantListToSpec converts the use case's GrantList to the contract's.
func GrantListToSpec(v permission.GrantList) spec.GrantList {
	return spec.GrantList{
		Grants: mapSlice(v.Grants, GrantToSpec),
	}
}

// GrantOutputToSpec converts the use case's GrantOutput to the contract's.
func GrantOutputToSpec(v permission.GrantOutput) spec.GrantOutput {
	return spec.GrantOutput(v)
}

// MuteToSpec converts the use case's Mute to the contract's.
func MuteToSpec(v permission.MuteView) spec.Mute {
	return spec.Mute(v)
}

// MuteInputFromSpec converts the contract's MuteInput to the use case's.
func MuteInputFromSpec(v spec.MuteInput) permission.MuteInput {
	return permission.MuteInput(v)
}

// MuteListToSpec converts the use case's MuteList to the contract's.
func MuteListToSpec(v permission.MuteList) spec.MuteList {
	return spec.MuteList{
		Mutes: mapSlice(v.Mutes, MuteToSpec),
	}
}

// OpenRequestOutputToSpec converts the use case's OpenRequestOutput to the contract's.
func OpenRequestOutputToSpec(v permission.OpenRequestOutput) spec.OpenRequestOutput {
	return spec.OpenRequestOutput(v)
}

func editorToSpec(v library.Editor) spec.Editor {
	return spec.Editor{SessionID: v.SessionID, Agent: v.Agent, Machine: v.Machine, Ended: v.Ended, By: v.By}
}
