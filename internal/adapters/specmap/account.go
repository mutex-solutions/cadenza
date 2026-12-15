package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// AccountFromSpec converts the contract's Account to the use case's.
func AccountFromSpec(v spec.Account) account.AccountView {
	return account.AccountView{
		ID:        v.ID,
		Email:     v.Email,
		Name:      v.Name,
		Role:      v.Role,
		Suspended: v.Suspended,
		CreatedAt: v.CreatedAt,
		Usage:     UsageFromSpec(v.Usage),
	}
}

// AccountToSpec converts the use case's Account to the contract's.
func AccountToSpec(v account.AccountView) spec.Account {
	return spec.Account{
		ID:        v.ID,
		Email:     v.Email,
		Name:      v.Name,
		Role:      v.Role,
		Suspended: v.Suspended,
		CreatedAt: v.CreatedAt,
		Usage:     UsageToSpec(v.Usage),
	}
}

// AccountListFromSpec converts the contract's AccountList to the use case's.
func AccountListFromSpec(v spec.AccountList) account.AccountList {
	return account.AccountList{
		Accounts: mapSlice(v.Accounts, AccountFromSpec),
	}
}

// AccountListToSpec converts the use case's AccountList to the contract's.
func AccountListToSpec(v account.AccountList) spec.AccountList {
	return spec.AccountList{
		Accounts: mapSlice(v.Accounts, AccountToSpec),
	}
}

// AccountQuotaInputFromSpec converts the contract's AccountQuotaInput to the use case's.
func AccountQuotaInputFromSpec(v spec.AccountQuotaInput) account.AccountQuotaInput {
	return account.AccountQuotaInput(v)
}

// AccountQuotaInputToSpec converts the use case's AccountQuotaInput to the contract's.
func AccountQuotaInputToSpec(v account.AccountQuotaInput) spec.AccountQuotaInput {
	return spec.AccountQuotaInput(v)
}

// AccountReportListFromSpec converts the contract's AccountReportList to the use case's.
func AccountReportListFromSpec(v spec.AccountReportList) account.AccountReportList {
	return account.AccountReportList{
		Reports: mapSlice(v.Reports, ReportSummaryFromSpec),
	}
}

// AccountReportListToSpec converts the use case's AccountReportList to the contract's.
func AccountReportListToSpec(v account.AccountReportList) spec.AccountReportList {
	return spec.AccountReportList{
		Reports: mapSlice(v.Reports, ReportSummaryToSpec),
	}
}

// AccountSuspendInputFromSpec converts the contract's AccountSuspendInput to the use case's.
func AccountSuspendInputFromSpec(v spec.AccountSuspendInput) account.AccountSuspendInput {
	return account.AccountSuspendInput(v)
}

// AccountSuspendInputToSpec converts the use case's AccountSuspendInput to the contract's.
func AccountSuspendInputToSpec(v account.AccountSuspendInput) spec.AccountSuspendInput {
	return spec.AccountSuspendInput(v)
}

// AdminActionFromSpec converts the contract's AdminAction to the use case's.
func AdminActionFromSpec(v spec.AdminAction) account.AdminAction {
	return account.AdminAction(v)
}

// AdminActionToSpec converts the use case's AdminAction to the contract's.
func AdminActionToSpec(v account.AdminAction) spec.AdminAction {
	return spec.AdminAction(v)
}

// AdminLogFromSpec converts the contract's AdminLog to the use case's.
func AdminLogFromSpec(v spec.AdminLog) account.AdminLog {
	return account.AdminLog{
		Items: mapSlice(v.Items, AdminActionFromSpec),
	}
}

// AdminLogToSpec converts the use case's AdminLog to the contract's.
func AdminLogToSpec(v account.AdminLog) spec.AdminLog {
	return spec.AdminLog{
		Items: mapSlice(v.Items, AdminActionToSpec),
	}
}

// ImportOutputFromSpec converts the contract's ImportOutput to the use case's.
func ImportOutputFromSpec(v spec.ImportOutput) account.ImportOutput {
	return account.ImportOutput(v)
}

// ImportOutputToSpec converts the use case's ImportOutput to the contract's.
func ImportOutputToSpec(v account.ImportOutput) spec.ImportOutput {
	return spec.ImportOutput(v)
}

// InviteFromSpec converts the contract's Invite to the use case's.
func InviteFromSpec(v spec.Invite) account.InviteView {
	return account.InviteView(v)
}

// InviteToSpec converts the use case's Invite to the contract's.
func InviteToSpec(v account.InviteView) spec.Invite {
	return spec.Invite(v)
}

// InviteInfoFromSpec converts the contract's InviteInfo to the use case's.
func InviteInfoFromSpec(v spec.InviteInfo) account.InviteInfo {
	return account.InviteInfo(v)
}

// InviteInfoToSpec converts the use case's InviteInfo to the contract's.
func InviteInfoToSpec(v account.InviteInfo) spec.InviteInfo {
	return spec.InviteInfo(v)
}

// InviteInputFromSpec converts the contract's InviteInput to the use case's.
func InviteInputFromSpec(v spec.InviteInput) account.InviteInput {
	return account.InviteInput(v)
}

// InviteInputToSpec converts the use case's InviteInput to the contract's.
func InviteInputToSpec(v account.InviteInput) spec.InviteInput {
	return spec.InviteInput(v)
}

// InviteListFromSpec converts the contract's InviteList to the use case's.
func InviteListFromSpec(v spec.InviteList) account.InviteList {
	return account.InviteList{
		Invites: mapSlice(v.Invites, InviteFromSpec),
	}
}

// InviteListToSpec converts the use case's InviteList to the contract's.
func InviteListToSpec(v account.InviteList) spec.InviteList {
	return spec.InviteList{
		Invites: mapSlice(v.Invites, InviteToSpec),
	}
}

// InviteOutputFromSpec converts the contract's InviteOutput to the use case's.
func InviteOutputFromSpec(v spec.InviteOutput) account.InviteOutput {
	return account.InviteOutput{
		InviteView: InviteFromSpec(v.Invite),
		Link:       v.Link,
		Emailed:    v.Emailed,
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

// MeFromSpec converts the contract's Me to the use case's.
func MeFromSpec(v spec.Me) account.Me {
	return account.Me(v)
}

// MeToSpec converts the use case's Me to the contract's.
func MeToSpec(v account.Me) spec.Me {
	return spec.Me(v)
}

// ReportResolveInputFromSpec converts the contract's ReportResolveInput to the use case's.
func ReportResolveInputFromSpec(v spec.ReportResolveInput) account.ReportResolveInput {
	return account.ReportResolveInput(v)
}

// ReportResolveInputToSpec converts the use case's ReportResolveInput to the contract's.
func ReportResolveInputToSpec(v account.ReportResolveInput) spec.ReportResolveInput {
	return spec.ReportResolveInput(v)
}

// ReportSummaryFromSpec converts the contract's ReportSummary to the use case's.
func ReportSummaryFromSpec(v spec.ReportSummary) account.ReportSummary {
	return account.ReportSummary(v)
}

// ReportSummaryToSpec converts the use case's ReportSummary to the contract's.
func ReportSummaryToSpec(v account.ReportSummary) spec.ReportSummary {
	return spec.ReportSummary(v)
}

// ReportViewFromSpec converts the contract's ReportView to the use case's.
func ReportViewFromSpec(v spec.ReportView) account.ReportView {
	return account.ReportView{
		ReportSummary: ReportSummaryFromSpec(v.ReportSummary),
		Snapshot:      v.Snapshot,
	}
}

// ReportViewToSpec converts the use case's ReportView to the contract's.
func ReportViewToSpec(v account.ReportView) spec.ReportView {
	return spec.ReportView{
		ReportSummary: ReportSummaryToSpec(v.ReportSummary),
		Snapshot:      v.Snapshot,
	}
}

// ServerModeFromSpec converts the contract's ServerMode to the use case's.
func ServerModeFromSpec(v spec.ServerMode) account.ServerMode {
	return account.ServerMode(v)
}

// ServerModeToSpec converts the use case's ServerMode to the contract's.
func ServerModeToSpec(v account.ServerMode) spec.ServerMode {
	return spec.ServerMode(v)
}

// UsageFromSpec converts the contract's Usage to the use case's.
func UsageFromSpec(v spec.Usage) account.Usage {
	return account.Usage(v)
}

// UsageToSpec converts the use case's Usage to the contract's.
func UsageToSpec(v account.Usage) spec.Usage {
	return spec.Usage(v)
}
