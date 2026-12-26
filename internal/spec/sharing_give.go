package spec

// Giving an artifact itself to a person by name, and leaving one again. The
// person answers with shared-decide, which takes an artifact's id too.

// ShareGiveInput opens an artifact to one person; give it to several with one
// call each.
type ShareGiveInput struct {
	// To is a @handle or an email. An email opens only for the account that has
	// that address, confirmed.
	To string `json:"to"`
	// Role is edit or view.
	Role string `json:"role"`
	// EndsAt is until when the invitation waits, in Unix milliseconds, at most
	// 30 days ahead; 14 days when unset. Who accepted stays.
	EndsAt int64 `json:"ends_at,omitempty"`
	// As is SendInput.As: the person and everybody in the artifact see it.
	As string `json:"as,omitempty"`
}

// ShareGiven is the person's line in sharing, as only the owner sees it. State
// is invited until they are in: it never says that somebody declined or takes
// nothing from you, nor that an address has no account.
type ShareGiven struct {
	With SharedWith `json:"with"`
	// NoMail says that no email went out, because this server sends none.
	NoMail bool `json:"no_mail,omitempty"`
}

// GiveEndpoints are giving and leaving. They are part of Endpoints.
var GiveEndpoints = []Endpoint{
	{Name: "share-give", Method: "POST", Path: "/api/v1/artifacts/{id}/people", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Open one of your artifacts itself to a person, to view or to edit, once they accept. Again with the same role it changes nothing and sends nothing.",
		Input:   ShareGiveInput{}, Output: ShareGiven{}},
	{Name: "shared-leave", Method: "DELETE", Path: "/api/v1/shared-artifacts/{id}", Auth: AuthOwner, Guard: GuardShared, Role: RoleView,
		Summary: "Leave an artifact somebody shared with you. Only a new invitation lets you in again."},
}

func init() { Endpoints = append(Endpoints, GiveEndpoints...) }
