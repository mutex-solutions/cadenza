package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// ShareLinkInputFromSpec converts the contract's ShareLinkInput to the use case's.
func ShareLinkInputFromSpec(v spec.ShareLinkInput) sharing.ShareLinkInput {
	return sharing.ShareLinkInput(v)
}

// ShareLinkSetFromSpec converts the contract's ShareLinkSetInput to the use case's.
func ShareLinkSetFromSpec(v spec.ShareLinkSetInput) sharing.ShareLinkSet {
	return sharing.ShareLinkSet(v)
}

// ShareLinkToSpec converts the use case's ShareLinkView to the contract's.
func ShareLinkToSpec(v sharing.ShareLinkView) spec.ShareLink {
	return spec.ShareLink{ID: v.ID, ArtifactID: v.ArtifactID, Name: v.Name, Role: v.Role, OnePerson: v.OnePerson, State: v.State, EndsAt: v.EndsAt,
		UsedBy: (*spec.Person)(v.UsedBy), CreatedAt: v.CreatedAt, Address: v.Address}
}
