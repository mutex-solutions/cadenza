package spec

// Links that let people into an artifact itself: whoever signs in and accepts
// one has the artifact, with the link's role.

// What a link does now.
const (
	ShareLinkOpen  = "open"
	ShareLinkUsed  = "used"  // it was for one person, and somebody accepted it
	ShareLinkOff   = "off"   // you switched it off
	ShareLinkEnded = "ended" // its end has passed
	// ShareLinkTakenDown: an admin took it down after a report.
	ShareLinkTakenDown = "taken_down"
)

// ShareLinkInput makes a link.
type ShareLinkInput struct {
	// Name is for you alone.
	Name string `json:"name,omitempty"`
	// Role is view or edit.
	Role string `json:"role"`
	// OnePerson: the first who accepts has it, and it lets nobody else in.
	OnePerson bool `json:"one_person,omitempty"`
	// EndsAt is when it stops letting people in (Unix ms), 0 for never;
	// without it 7 days from now. People who joined keep access.
	EndsAt *int64 `json:"ends_at,omitempty"`
	// EndsInDays goes before EndsAt: days from now by the server's clock, 0
	// for never.
	EndsInDays *int `json:"ends_in_days,omitempty"`
	// SendID names this one press (8 to 64 letters, digits, dashes or
	// underscores): asked again with it, the answer is the same link.
	SendID string `json:"send_id"`
	// As is SendInput.As: whoever opens the link sees who shares.
	As string `json:"as,omitempty"`
}

// ShareLinkSetInput changes a link; a field left out stays as it is.
type ShareLinkSetInput struct {
	Name   *string `json:"name,omitempty"`
	On     *bool   `json:"on,omitempty"`
	EndsAt *int64  `json:"ends_at,omitempty"`
	// EndsInDays is ShareLinkInput's.
	EndsInDays *int `json:"ends_in_days,omitempty"`
}

// ShareLinkRenewInput names the link to reset.
type ShareLinkRenewInput struct {
	// Address is the current link. Repeating the call with the same value
	// does not reset it a second time.
	Address string `json:"address"`
}

// ShareLinkTokenInput takes the token or the full link. It is
// always in the body: servers and proxies log requested URLs.
type ShareLinkTokenInput struct {
	Token string `json:"token"`
	// As is the @name you will be seen by, for share-link-accept alone: see
	// ShareDecision.As.
	As string `json:"as,omitempty"`
}

// ShareLink is a link of yours.
type ShareLink struct {
	ID         string `json:"id"`
	ArtifactID string `json:"artifact_id"`
	Name       string `json:"name,omitempty"`
	Role       string `json:"role"`
	OnePerson  bool   `json:"one_person,omitempty"`
	// State is open, used, off, ended or taken_down.
	State  string `json:"state"`
	EndsAt int64  `json:"ends_at,omitempty"`
	// UsedBy is who accepted a link for one person.
	UsedBy    *Person `json:"used_by,omitempty"`
	CreatedAt int64   `json:"created_at"`
	// Address is what you hand out. Only share-link-create, share-link-renew
	// and share-link-address answer it.
	Address string `json:"address,omitempty"`
}

// ShareLinkEndpoints are the links to an artifact. They are part of Endpoints.
var ShareLinkEndpoints = []Endpoint{
	{Name: "share-link-create", Method: "POST", Path: "/api/v1/artifacts/{id}/links", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Make a link to one of your artifacts: whoever signs in and accepts it can view or edit the artifact itself.",
		Input:   ShareLinkInput{}, Output: ShareLink{}},
	{Name: "share-link-set", Method: "POST", Path: "/api/v1/share-links/{id}", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Change a link's name or end, or switch it off or on. People who joined keep access.", Input: ShareLinkSetInput{}, Output: ShareLink{}},
	{Name: "share-link-renew", Method: "POST", Path: "/api/v1/share-links/{id}/renew", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Reset a link. The old link stops working. No one loses access. A one-person link can be used again if active.",
		Input:   ShareLinkRenewInput{}, Output: ShareLink{}},
	{Name: "share-link-address", Method: "POST", Path: "/api/v1/share-links/{id}/address", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Get a share link to copy it again.", Output: ShareLink{}},
	{Name: "share-link-delete", Method: "DELETE", Path: "/api/v1/share-links/{id}", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Delete a link. People who joined keep access."},
	{Name: "share-link-look", Method: "POST", Path: "/api/v1/share-links/look", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "What a link leads to before you accept it: who shares it, what kind of thing, and your role; no title.",
		Input:   ShareLinkTokenInput{}, Output: SharedItem{}},
	{Name: "share-link-accept", Method: "POST", Path: "/api/v1/share-links/accept", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Accept a link: the artifact is in your library and in Shared with you. Accepted again, the answer is the same.",
		Input:   ShareLinkTokenInput{}, Output: SharedItem{}},
}

func init() { Endpoints = append(Endpoints, ShareLinkEndpoints...) }
