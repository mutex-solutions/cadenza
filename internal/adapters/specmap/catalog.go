package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
)

// MakeTemplateOutputFromSpec converts the contract's MakeTemplateOutput to the use case's.
func MakeTemplateOutputFromSpec(v spec.MakeTemplateOutput) catalog.MakeTemplateOutput {
	return catalog.MakeTemplateOutput(v)
}

// MakeTemplateOutputToSpec converts the use case's MakeTemplateOutput to the contract's.
func MakeTemplateOutputToSpec(v catalog.MakeTemplateOutput) spec.MakeTemplateOutput {
	return spec.MakeTemplateOutput(v)
}

// TemplateInfoFromSpec converts the contract's TemplateInfo to the use case's.
func TemplateInfoFromSpec(v spec.TemplateInfo) catalog.TemplateInfo {
	return catalog.TemplateInfo(v)
}

// TemplateInfoToSpec converts the use case's TemplateInfo to the contract's.
func TemplateInfoToSpec(v catalog.TemplateInfo) spec.TemplateInfo {
	return spec.TemplateInfo(v)
}

// TemplateListFromSpec converts the contract's TemplateList to the use case's.
func TemplateListFromSpec(v spec.TemplateList) catalog.TemplateList {
	return catalog.TemplateList{
		Templates: mapSlice(v.Templates, TemplateSummaryFromSpec),
	}
}

// TemplateListToSpec converts the use case's TemplateList to the contract's.
func TemplateListToSpec(v catalog.TemplateList) spec.TemplateList {
	return spec.TemplateList{
		Templates: mapSlice(v.Templates, TemplateSummaryToSpec),
	}
}

// TemplateSummaryFromSpec converts the contract's TemplateSummary to the use case's.
func TemplateSummaryFromSpec(v spec.TemplateSummary) catalog.TemplateSummary {
	return catalog.TemplateSummary(v)
}

// TemplateSummaryToSpec converts the use case's TemplateSummary to the contract's.
func TemplateSummaryToSpec(v catalog.TemplateSummary) spec.TemplateSummary {
	return spec.TemplateSummary(v)
}
