package spec

// CopyLinkInput makes a copy by link. Version is the published version to
// freeze; 0 means the latest. The copy stays at it until you update it.
type CopyLinkInput struct {
	HostID  string `json:"host_id"`
	Version int    `json:"version,omitempty"`
	// Name is what you call the link, at most 80 characters; nobody else sees it.
	Name string `json:"name,omitempty"`
	// EndsAt (Unix milliseconds, at most ten years ahead; 0 is never) is when
	// nobody new can accept it any more. Who has it by then keeps it.
	EndsAt int64 `json:"ends_at,omitempty"`
	// EndsInDays goes before EndsAt: days from now by the server's clock, 0
	// for never.
	EndsInDays *int `json:"ends_in_days,omitempty"`
	// OnePerson: only the first who accepts it gets it.
	OnePerson bool `json:"one_person,omitempty"`
	// As is SendInput.As: whoever opens the link sees who shares.
	As string `json:"as,omitempty"`
	// SendID is 8 to 64 letters, digits, dashes or underscores you choose for
	// this link: the same call again answers with the link it made.
	SendID string `json:"send_id"`
}

// CopyLinkAcceptInput names a copy by link: the last part of the link, or all
// of it.
type CopyLinkAcceptInput struct {
	Slug string `json:"slug"`
	// As is the handle the app showed ("They will see you as"), as in
	// ShareDecision.As.
	As string `json:"as,omitempty"`
}

// CopyReadersQuery reads on after the Next of an earlier answer.
type CopyReadersQuery struct {
	After string `json:"after,omitempty"`
}

// CopyReaders is who accepted a copy by link, the first first. State is
// CopySent, or CopyTakenDown. Used says that a link for one person was used,
// also when that person's account is gone.
type CopyReaders struct {
	State     string       `json:"state"`
	OnePerson bool         `json:"one_person,omitempty"`
	Used      bool         `json:"used,omitempty"`
	People    []CopyReader `json:"people"`
	Next      string       `json:"next,omitempty"`
}

// CopyReader is one account that accepted a copy, as others see it. It stays
// listed when they take the copy out of their own library: you aren't told.
type CopyReader struct {
	ID         string `json:"id"`
	Handle     string `json:"handle,omitempty"`
	Name       string `json:"name"`
	AcceptedAt int64  `json:"accepted_at"`
}
