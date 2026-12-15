package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
)

// MakeTemplateOutputToSpec converts the use case's MakeTemplateOutput to the contract's.
func MakeTemplateOutputToSpec(v catalog.MakeTemplateOutput) spec.MakeTemplateOutput {
	return spec.MakeTemplateOutput(v)
}

// TemplateInfoToSpec converts the use case's TemplateInfo to the contract's.
func TemplateInfoToSpec(v catalog.TemplateInfo) spec.TemplateInfo {
	return spec.TemplateInfo(v)
}

// TemplateListToSpec converts the use case's TemplateList to the contract's.
func TemplateListToSpec(v catalog.TemplateList) spec.TemplateList {
	return spec.TemplateList{
		Templates: mapSlice(v.Templates, TemplateSummaryToSpec),
	}
}

// TemplateSummaryToSpec converts the use case's TemplateSummary to the contract's.
func TemplateSummaryToSpec(v catalog.TemplateSummary) spec.TemplateSummary {
	return spec.TemplateSummary(v)
}
