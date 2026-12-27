package sharing

// Person is an account as others see it.
type Person struct {
	ID        string `json:"id"`
	Handle    string `json:"handle"`
	Name      string `json:"name"`
	Server    string `json:"server"`
	LooksLike string `json:"looks_like,omitempty"`
	// Was is the handle they had until a change in the last 90 days, for
	// people who know them.
	Was      string `json:"was,omitempty"`
	WasUntil int64  `json:"was_until,omitempty"`
	// UsedBefore is somebody the viewer knows who had this handle before.
	UsedBefore      string `json:"used_before,omitempty"`
	UsedBeforeUntil int64  `json:"used_before_until,omitempty"`
}

// SharedItem is one copy sent to the owner. A request has no title.
type SharedItem struct {
	// What is one of sharingdomain.Item*.
	What  string `json:"what,omitempty"`
	ID    string `json:"id"`
	From  Person `json:"from"`
	State string `json:"state"`
	Kind  string `json:"kind"`
	Role  string `json:"role,omitempty"` // of ItemOriginal
	// LinkRole is what a link gives others, for who has the artifact already
	// with less: the link doesn't raise them.
	LinkRole  string `json:"link_role,omitempty"`
	Title     string `json:"title,omitempty"`
	Version   int    `json:"version,omitempty"`
	Link      string `json:"link,omitempty"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// SharedList is Shared with you and the share requests.
type SharedList struct {
	Items []SharedItem `json:"items"`
}

// SharedCopy is an accepted copy with its content.
type SharedCopy struct {
	Item    SharedItem  `json:"item"`
	Content CopyContent `json:"content"`
	Origin  CopyOrigin  `json:"origin"`
}

// ShareTitle is a share request's title, shown only when asked.
type ShareTitle struct {
	Title string `json:"title"`
}

// PeopleSettings is Settings → People.
type PeopleSettings struct {
	Handle     string   `json:"handle"`
	Name       string   `json:"name"`
	Email      string   `json:"email,omitempty"`
	WhoCanSend string   `json:"who_can_send"`
	Contacts   []Person `json:"contacts"`
	Blocked    []Person `json:"blocked"`
	// SentTo is the people here who hold a copy from the owner and are in
	// neither list above.
	SentTo []Person `json:"sent_to"`
	Names
}

// PeopleInput changes the owner's profile; nil fields stay as they are.
// With HandleFirst, Handle is only for an owner who has no live one.
type PeopleInput struct {
	Handle      *string `json:"handle,omitempty"`
	HandleFirst *bool   `json:"handle_first,omitempty"`
	Name        *string `json:"name,omitempty"`
	Email       *string `json:"email,omitempty"`
	WhoCanSend  *string `json:"who_can_send,omitempty"`
	HandleSeen  *bool   `json:"handle_seen,omitempty"`
}

// PersonPage is everything with one person.
type PersonPage struct {
	Person   Person       `json:"person"`
	Sent     []SentCopy   `json:"sent"`
	Received []SharedItem `json:"received"`
	Always   bool         `json:"always"`
	Blocked  bool         `json:"blocked"`
}
