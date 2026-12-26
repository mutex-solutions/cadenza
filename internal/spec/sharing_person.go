package spec

// What the owner of an artifact does later with somebody on it, and what
// somebody it is shared with reports.

// SharePersonInput is one change: a role, or removed.
type SharePersonInput struct {
	// Role is edit or view.
	Role string `json:"role,omitempty"`
	// Removed puts them out, or takes the invitation back. No link lets them in
	// again, only share-give.
	Removed bool `json:"removed,omitempty"`
	// RenewLink gives the link they came by a new address, with removed.
	RenewLink bool `json:"renew_link,omitempty"`
}

// SharePersonChanged is what became of the person.
type SharePersonChanged struct {
	// With is their line in sharing; left out once they are removed.
	With *SharedWith `json:"with,omitempty"`
	// Link is the link that got a new address, with it. Left out when they came
	// by no link, or it is deleted or taken down, or they were removed before.
	Link *ShareLink `json:"link,omitempty"`
}

// PersonEndpoints are part of Endpoints.
var PersonEndpoints = []Endpoint{
	{Name: "share-person-set", Method: "POST", Path: "/api/v1/artifacts/{id}/people/{person}", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Give somebody on one of your artifacts another role, or remove them. {person} is person.id in sharing, or link_id for an address that has not accepted. Removing somebody who is not there is no error.",
		Input:   SharePersonInput{}, Output: SharePersonChanged{}},
	{Name: "shared-artifact-report", Method: "POST", Path: "/api/v1/shared-artifacts/{id}/report", Auth: AuthOwner, Guard: GuardShared, Role: RoleView,
		Summary: "Report an artifact somebody shared with you to the admins, who then see the version you had open. You stay in, and nobody is blocked.", Input: ShareReportInput{}},
}

func init() { Endpoints = append(Endpoints, PersonEndpoints...) }
