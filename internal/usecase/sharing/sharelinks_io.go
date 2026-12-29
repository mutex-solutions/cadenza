package sharing

// ShareLinkInput makes a link to an artifact.
type ShareLinkInput struct {
	Name string
	// Role is librarydomain.RoleView or RoleEdit.
	Role      string
	OnePerson bool
	// EndsAt is in Unix milliseconds, 0 for never; nil is ShareLinkTTL from now.
	EndsAt *int64
	// EndsInDays goes before EndsAt: days from now, 0 for never.
	EndsInDays *int
	// SendID is the caller's own for one press: again it answers the same link.
	SendID string
	// As is SendInput.As: whoever opens the link sees it.
	As string
}

// ShareLinkSet changes a link; nil fields stay as they are.
type ShareLinkSet struct {
	Name   *string
	On     *bool
	EndsAt *int64
	// EndsInDays is ShareLinkInput's.
	EndsInDays *int
}

// ShareLinkView is a link as its owner sees it.
type ShareLinkView struct {
	ID         string
	ArtifactID string
	Name       string
	Role       string
	OnePerson  bool
	State      string // sharingdomain.ShareLink*
	EndsAt     int64
	// UsedBy is who accepted a link for one person; nil when nobody did, or
	// their account is gone.
	UsedBy    *Person
	CreatedAt int64
	// Address is what the owner hands out. Only the calls that make, renew or
	// ask for it fill it.
	Address string
}
