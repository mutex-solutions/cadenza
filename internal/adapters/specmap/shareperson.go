package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// PersonSetFromSpec converts the contract's SharePersonInput to the use case's.
func PersonSetFromSpec(v spec.SharePersonInput) sharing.PersonSet { return sharing.PersonSet(v) }

// PersonChangedToSpec converts the use case's PersonChanged to the contract's.
func PersonChangedToSpec(v sharing.PersonChanged) spec.SharePersonChanged {
	var out spec.SharePersonChanged
	if v.With != nil {
		with := sharedWithToSpec(*v.With)
		out.With = &with
	}
	if v.Link != nil {
		link := ShareLinkToSpec(*v.Link)
		out.Link = &link
	}
	return out
}
