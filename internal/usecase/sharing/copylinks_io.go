package sharing

// CopyLinkInput makes a copy by link on a share host. Version is the published
// version to freeze; 0 means the latest.
type CopyLinkInput struct {
	HostID  string `json:"host_id"`
	Version int    `json:"version,omitempty"`
	// Name is only for the owner; EndsAt (Unix milliseconds) is 0 for never.
	Name   string `json:"name,omitempty"`
	EndsAt int64  `json:"ends_at,omitempty"`
	// EndsInDays goes before EndsAt: days from now, 0 for never.
	EndsInDays *int `json:"ends_in_days,omitempty"`
	// OnePerson: only the first who accepts it comes in.
	OnePerson bool `json:"one_person,omitempty"`
	// As is SendInput.As: whoever opens the link sees it.
	As string `json:"as,omitempty"`
	// SendID names this link: the same again returns the link it made.
	SendID string `json:"send_id"`
}

// CopyReaders is who accepted a copy by its link, the first first, and whether
// a link for one person was used. After Next more follow.
type CopyReaders struct {
	State     string       `json:"state"`
	OnePerson bool         `json:"one_person,omitempty"`
	Used      bool         `json:"used,omitempty"`
	People    []CopyReader `json:"people"`
	Next      string       `json:"next,omitempty"`
}

// CopyReader is one account that accepted a copy: never its email.
type CopyReader struct {
	ID         string `json:"id"`
	Handle     string `json:"handle,omitempty"`
	Name       string `json:"name"`
	AcceptedAt int64  `json:"accepted_at"`
}
