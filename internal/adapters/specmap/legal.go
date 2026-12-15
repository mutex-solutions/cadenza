package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// CounterFromSpec converts the contract's Counter to the use case's.
func CounterFromSpec(v spec.Counter) legal.OperatorCounter {
	return legal.OperatorCounter(v)
}

// CounterToSpec converts the use case's Counter to the contract's.
func CounterToSpec(v legal.OperatorCounter) spec.Counter {
	return spec.Counter(v)
}

// CounterInputFromSpec converts the contract's CounterInput to the use case's.
func CounterInputFromSpec(v spec.CounterInput) legal.CounterInput {
	return legal.CounterInput(v)
}

// CounterInputToSpec converts the use case's CounterInput to the contract's.
func CounterInputToSpec(v legal.CounterInput) spec.CounterInput {
	return spec.CounterInput(v)
}

// CounterOutputFromSpec converts the contract's CounterOutput to the use case's.
func CounterOutputFromSpec(v spec.CounterOutput) legal.CounterOutput {
	return legal.CounterOutput(v)
}

// CounterOutputToSpec converts the use case's CounterOutput to the contract's.
func CounterOutputToSpec(v legal.CounterOutput) spec.CounterOutput {
	return spec.CounterOutput(v)
}

// DecideReportInputFromSpec converts the contract's DecideReportInput to the use case's.
func DecideReportInputFromSpec(v spec.DecideReportInput) legal.DecideReportInput {
	return legal.DecideReportInput(v)
}

// DecideReportInputToSpec converts the use case's DecideReportInput to the contract's.
func DecideReportInputToSpec(v legal.DecideReportInput) spec.DecideReportInput {
	return spec.DecideReportInput(v)
}

// ReportFromSpec converts the contract's Report to the use case's.
func ReportFromSpec(v spec.Report) legal.OperatorReport {
	return legal.OperatorReport{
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
		Counter:   mapPtr(v.Counter, CounterFromSpec),
	}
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
		Counter:   mapPtr(v.Counter, CounterToSpec),
	}
}

// ReportInputFromSpec converts the contract's ReportInput to the use case's.
func ReportInputFromSpec(v spec.ReportInput) legal.ReportInput {
	return legal.ReportInput(v)
}

// ReportInputToSpec converts the use case's ReportInput to the contract's.
func ReportInputToSpec(v legal.ReportInput) spec.ReportInput {
	return spec.ReportInput(v)
}

// ReportListFromSpec converts the contract's ReportList to the use case's.
func ReportListFromSpec(v spec.ReportList) legal.ReportList {
	return legal.ReportList{
		Reports: mapSlice(v.Reports, ReportFromSpec),
	}
}

// ReportListToSpec converts the use case's ReportList to the contract's.
func ReportListToSpec(v legal.ReportList) spec.ReportList {
	return spec.ReportList{
		Reports: mapSlice(v.Reports, ReportToSpec),
	}
}

// ReportOutputFromSpec converts the contract's ReportOutput to the use case's.
func ReportOutputFromSpec(v spec.ReportOutput) legal.ReportOutput {
	return legal.ReportOutput(v)
}

// ReportOutputToSpec converts the use case's ReportOutput to the contract's.
func ReportOutputToSpec(v legal.ReportOutput) spec.ReportOutput {
	return spec.ReportOutput(v)
}
