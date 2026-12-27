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
	// RenewLink resets the link they used when removing them.
	RenewLink bool `json:"renew_link,omitempty"`
}

// SharePersonChanged is what became of the person.
type SharePersonChanged struct {
	// With is their line in sharing; left out once they are removed.
	With *SharedWith `json:"with,omitempty"`
	// Link is the reset link, ready to copy. Left out when they came
	// by no link, or it is deleted or taken down, or they were removed before.
	Link *ShareLink `json:"link,omitempty"`
}

// PersonEndpoints are part of Endpoints.
var PersonEndpoints = []Endpoint{
	{Name: "share-person-set", Method: "POST", Path: "/api/v1/artifacts/{id}/people/{person}", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Change a person's role or remove them. Use person.id from sharing for {person}, or link_id for an unaccepted email invitation. Removing someone already absent succeeds.",
		Input:   SharePersonInput{}, Output: SharePersonChanged{}},
	{Name: "shared-artifact-report", Method: "POST", Path: "/api/v1/shared-artifacts/{id}/report", Auth: AuthOwner, Guard: GuardShared, Role: RoleView,
		Summary: "Report an artifact somebody shared with you to the admins, who then see the version you had open. You stay in, and nobody is blocked.", Input: ShareReportInput{}},
}

func init() { Endpoints = append(Endpoints, PersonEndpoints...) }
