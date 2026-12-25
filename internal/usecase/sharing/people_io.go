package sharing

// Person is an account as others see it.
type Person struct {
	ID        string `json:"id"`
	Handle    string `json:"handle"`
	Name      string `json:"name"`
	Server    string `json:"server"`
	LooksLike string `json:"looks_like,omitempty"`
}

// SharedItem is one copy sent to the owner. A request has no title.
type SharedItem struct {
	// What is sharingdomain.ItemCopy.
	What      string `json:"what,omitempty"`
	ID        string `json:"id"`
	From      Person `json:"from"`
	State     string `json:"state"`
	Kind      string `json:"kind"`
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
}

// PeopleInput changes the owner's profile; nil fields stay as they are.
type PeopleInput struct {
	Handle     *string `json:"handle,omitempty"`
	Name       *string `json:"name,omitempty"`
	Email      *string `json:"email,omitempty"`
	WhoCanSend *string `json:"who_can_send,omitempty"`
}

// PersonPage is everything with one person.
type PersonPage struct {
	Person   Person       `json:"person"`
	Sent     []SentCopy   `json:"sent"`
	Received []SharedItem `json:"received"`
	Always   bool         `json:"always"`
	Blocked  bool         `json:"blocked"`
}
