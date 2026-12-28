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
	return spec.TemplateInfo{
		Kind: v.Kind, Group: v.Group, Name: v.Name, Title: v.Title, Version: v.Version, Source: v.Source,
		Definition: v.Definition, Guide: v.Guide, Example: v.Example, Waiting: v.Waiting,
		Blocks: mapSlice(v.Blocks, func(b catalog.TemplateBlock) spec.TemplateBlock { return spec.TemplateBlock(b) }),
	}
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

func catalogEntry(e catalog.Entry) spec.CatalogEntry { return spec.CatalogEntry(e) }

// CatalogListToSpec maps the recent entries and the complete list.
func CatalogListToSpec(v catalog.List) spec.CatalogList {
	return spec.CatalogList{Recent: mapSlice(v.Recent, catalogEntry), Items: mapSlice(v.Items, catalogEntry)}
}

// CatalogItemToSpec maps a definition, its history and the threads that use it.
func CatalogItemToSpec(v catalog.Item) spec.CatalogItem {
	return spec.CatalogItem{Entry: catalogEntry(v.Entry), Definition: v.Definition, Versions: mapSlice(v.Versions, func(a catalog.Version) spec.CatalogVersion { return spec.CatalogVersion(a) }), UsedIn: mapSlice(v.UsedIn, func(a catalog.Thread) spec.CatalogThread { return spec.CatalogThread(a) }), UsedInMore: v.UsedInMore, Blocks: mapSlice(v.Blocks, func(a catalog.Block) spec.CatalogBlock { return spec.CatalogBlock(a) }), Titles: v.Titles}
}

// CatalogCheckToSpec maps the result of checking a paste before storage.
func CatalogCheckToSpec(v catalog.Check) spec.CatalogCheck {
	return spec.CatalogCheck{Entry: catalogEntry(v.Entry), Definition: v.Definition, Problems: v.Problems, Warnings: v.Warnings, Exists: v.Exists}
}
