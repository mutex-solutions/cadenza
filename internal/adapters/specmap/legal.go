package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// CounterToSpec converts the use case's Counter to the contract's.
func CounterToSpec(v legal.OperatorCounter) spec.Counter {
	return spec.Counter(v)
}

// CounterInputFromSpec converts the contract's CounterInput to the use case's.
func CounterInputFromSpec(v spec.CounterInput) legal.CounterInput {
	return legal.CounterInput{Name: v.Name, Email: v.Email, Address: v.Address, Details: v.Details,
		GoodFaithMistake: v.GoodFaithMistake, ConsentJurisdiction: v.ConsentJurisdiction, Signature: v.Signature, SenderShown: v.SenderShown}
}

// CounterOutputToSpec converts the use case's CounterOutput to the contract's.
func CounterOutputToSpec(v legal.CounterOutput) spec.CounterOutput {
	return spec.CounterOutput(v)
}

// DecideReportInputFromSpec converts the contract's DecideReportInput to the use case's.
func DecideReportInputFromSpec(v spec.DecideReportInput) legal.DecideReportInput {
	return legal.DecideReportInput(v)
}

// ReportToSpec converts the use case's Report to the contract's.
func ReportToSpec(v legal.OperatorReport) spec.Report {
	return spec.Report{
		ID:        v.ID,
		Reason:    v.Reason,
		Path:      v.Path,
		Name:      v.Name,
		Email:     v.Email,
		Details:   v.Details,
		Signature: v.Signature,
		Status:    v.Status,
		Note:      v.Note,
		CreatedAt: v.CreatedAt,
		DecidedAt: v.DecidedAt,
		More:      v.More,
		Own:       v.Own,
		Counter:   mapPtr(v.Counter, CounterToSpec),
		Shown:     mapPtr(v.Shown, ShownPageToSpec),
	}
}

// ReportInputFromSpec converts the contract's ReportInput to the use case's.
func ReportInputFromSpec(v spec.ReportInput) legal.ReportInput {
	return legal.ReportInput{URL: v.URL, Reason: v.Reason, Name: v.Name, Email: v.Email, Details: v.Details,
		GoodFaith: v.GoodFaith, Accurate: v.Accurate, Signature: v.Signature, Version: v.Version}
}

// ShownPageToSpec converts the use case's ShownPage to the contract's.
func ShownPageToSpec(v legal.ShownPage) spec.ShownPage {
	return spec.ShownPage(v)
}

// ReportListToSpec converts the use case's ReportList to the contract's.
func ReportListToSpec(v legal.ReportList) spec.ReportList {
	return spec.ReportList{
		Reports: mapSlice(v.Reports, ReportToSpec), Next: v.Next, Pending: v.Pending, Decided: v.Decided,
	}
}

// ReportOutputToSpec converts the use case's ReportOutput to the contract's.
func ReportOutputToSpec(v legal.ReportOutput) spec.ReportOutput {
	return spec.ReportOutput(v)
}
