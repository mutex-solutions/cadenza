package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// AccountToSpec converts the use case's Account to the contract's.
func AccountToSpec(v account.View) spec.Account {
	return spec.Account{
		ID:           v.ID,
		Email:        v.Email,
		Name:         v.Name,
		Handle:       v.Handle,
		Role:         v.Role,
		Suspended:    v.Suspended,
		Status:       v.Status,
		CreatedAt:    v.CreatedAt,
		LastActiveAt: v.LastActiveAt,
		Usage:        UsageToSpec(v.Usage),
	}
}

// AccountListToSpec converts the use case's AccountList to the contract's.
func AccountListToSpec(v account.List) spec.AccountList {
	return spec.AccountList{
		Accounts: mapSlice(v.Accounts, AccountToSpec),
	}
}

// AccountQuotaInputFromSpec converts the contract's AccountQuotaInput to the use case's.
func AccountQuotaInputFromSpec(v spec.AccountQuotaInput) account.QuotaInput {
	return account.QuotaInput(v)
}

// AccountReportListToSpec converts the use case's AccountReportList to the contract's.
func AccountReportListToSpec(v account.ReportList) spec.AccountReportList {
	return spec.AccountReportList{
		Reports: mapSlice(v.Reports, ReportSummaryToSpec),
	}
}

// AccountSuspendInputFromSpec converts the contract's AccountSuspendInput to the use case's.
func AccountSuspendInputFromSpec(v spec.AccountSuspendInput) account.SuspendInput {
	return account.SuspendInput(v)
}

// AdminActionToSpec converts the use case's AdminAction to the contract's.
func AdminActionToSpec(v account.AdminAction) spec.AdminAction {
	return spec.AdminAction(v)
}

// AdminLogToSpec converts the use case's AdminLog to the contract's.
func AdminLogToSpec(v account.AdminLog) spec.AdminLog {
	return spec.AdminLog{
		Items: mapSlice(v.Items, AdminActionToSpec),
		Next:  v.Next,
	}
}

// ExportStatusToSpec converts the use case's ExportStatus to the contract's.
func ExportStatusToSpec(v account.ExportStatus) spec.ExportStatus {
	return spec.ExportStatus(v)
}

// ImportOutputToSpec converts the use case's ImportOutput to the contract's.
func ImportOutputToSpec(v account.ImportOutput) spec.ImportOutput {
	return spec.ImportOutput{
		Artifacts: v.Artifacts, Files: v.Files, Missing: v.Missing,
		LeftOut: mapSlice(v.LeftOut, func(l account.LeftOut) spec.LeftOut { return spec.LeftOut(l) }),
	}
}

// InviteToSpec converts the use case's Invite to the contract's.
func InviteToSpec(v account.InviteView) spec.Invite {
	return spec.Invite(v)
}

// StoppedInvitesToSpec converts the use case's StoppedInvites to the contract's.
func StoppedInvitesToSpec(v account.StoppedInvites) spec.StoppedInvites {
	return spec.StoppedInvites(v)
}

// InviteInfoToSpec converts the use case's InviteInfo to the contract's.
func InviteInfoToSpec(v account.InviteInfo) spec.InviteInfo {
	return spec.InviteInfo(v)
}

// InviteInputFromSpec converts the contract's InviteInput to the use case's.
func InviteInputFromSpec(v spec.InviteInput) account.InviteInput {
	return account.InviteInput(v)
}

// InviteLinkInputFromSpec reads the number of places and lifetime.
func InviteLinkInputFromSpec(v spec.InviteLinkInput) account.InviteLinkInput {
	return account.InviteLinkInput(v)
}

// InviteLinkOutputToSpec returns the one-time receipt.
func InviteLinkOutputToSpec(v account.InviteLinkOutput) spec.InviteLinkOutput {
	return spec.InviteLinkOutput(v)
}

// InviteListToSpec converts the use case's InviteList to the contract's.
func InviteListToSpec(v account.InviteList) spec.InviteList {
	return spec.InviteList{
		Invites: mapSlice(v.Invites, InviteToSpec),
		Links:   mapSlice(v.Links, func(l account.InviteLink) spec.InviteLink { return spec.InviteLink(l) }),
	}
}

// InviteOutputToSpec converts the use case's InviteOutput to the contract's.
func InviteOutputToSpec(v account.InviteOutput) spec.InviteOutput {
	return spec.InviteOutput{
		Invite:  InviteToSpec(v.InviteView),
		Link:    v.Link,
		Emailed: v.Emailed,
	}
}

// MeToSpec converts the use case's Me to the contract's.
func MeToSpec(v account.Me) spec.Me {
	return spec.Me{OwnerID: v.OwnerID, Role: v.Role, Email: v.Email, PendingEmail: v.PendingEmail, Name: v.Name, Mode: v.Mode,
		NeedsPasskey: v.NeedsPasskey}
}

// ReportResolveInputFromSpec converts the contract's ReportResolveInput to the use case's.
func ReportResolveInputFromSpec(v spec.ReportResolveInput) account.ReportResolveInput {
	return account.ReportResolveInput(v)
}

// ReportSummaryToSpec converts the use case's ReportSummary to the contract's.
func ReportSummaryToSpec(v account.ReportSummary) spec.ReportSummary {
	return spec.ReportSummary(v)
}

// ReportViewToSpec converts the use case's ReportView to the contract's.
func ReportViewToSpec(v account.ReportView) spec.ReportView {
	return spec.ReportView{
		ReportSummary: ReportSummaryToSpec(v.ReportSummary),
		Snapshot:      v.Snapshot,
		Artifact:      v.Artifact,
		CopyState:     v.CopyState,
		CopyNow:       v.CopyNow,
		ShownAt:       v.ShownAt,
		SeenVersion:   v.SeenVersion,
	}
}

// ServerModeToSpec converts the use case's ServerMode to the contract's.
func ServerModeToSpec(v account.ServerMode) spec.ServerMode {
	return spec.ServerMode(v)
}

// LimitsToSpec gives the signed-in person the rates for their own account.
func LimitsToSpec(l kernel.AccountLimits) *spec.UsageLimits {
	return &spec.UsageLimits{
		InvitesPerDay: l.InvitesPerDay, ShareInvitesPerDay: l.ShareInvitesPerDay,
		CopiesPerHour: l.CopiesPerHour, RepeatPerHour: l.RepeatPerHour,
		CommentsPerMinute: l.CommentsPerMinute, VersionsPerMinute: l.VersionsPerMinute,
		Streams: l.Streams,
	}
}

// UsageToSpec converts the use case's Usage to the contract's.
func UsageToSpec(v account.Usage) spec.Usage {
	return spec.Usage{Artifacts: v.Artifacts, Bytes: v.Bytes, MaxArtifacts: v.MaxArtifacts, MaxBytes: v.MaxBytes, Machines: v.Machines}
}

// releaseURL is a release's page; only this address is ever linked.
const releaseURL = "https://github.com/mutex-solutions/cadenza/releases/tag/v"

// UpdateCheckToSpec converts the use case's UpdateCheck to the contract's,
// for a server that runs version. A check that is off names no new version.
func UpdateCheckToSpec(v account.UpdateCheck, version string) spec.UpdateCheck {
	out := spec.UpdateCheck{State: v.State, Request: v.Request, FirstAt: v.FirstAt, LastAt: v.LastAt, LastResult: v.LastResult}
	if v.State == account.UpdateCheckOn && spec.ReleaseOlder(version, v.Latest) {
		out.NewVersion, out.NewVersionURL = v.Latest, releaseURL+v.Latest
	}
	return out
}
