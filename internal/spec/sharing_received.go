package spec

// Shared with you and the share requests: what somebody sent you.

// What a row of Shared with you is.
const (
	SharedCopyItem = "copy" // a copy sent to you
	SharedPageItem = "page" // a public page somebody told you about
	// SharedOriginalItem is somebody else's artifact itself, by its own id:
	// shared-decide and shared-undo answer the invitation, thread-view opens it
	// once you are in, and shared-leave ends that. No other shared-* call takes it.
	SharedOriginalItem = "original"
)

// SharedItem is a copy sent to you. A request shows only who sent it and
// what kind of thing it is.
type SharedItem struct {
	ID string `json:"id"`
	// What is SharedCopyItem or SharedPageItem; a server before v0.3.9 leaves
	// it out and has only copies. Every shared-* call takes either's id. With
	// SharedQuery.What it can be SharedOriginalItem too.
	What  string `json:"what,omitempty"`
	From  Person `json:"from"`
	State string `json:"state"`
	Kind  string `json:"kind"`
	// Role is edit or view, for SharedOriginalItem only.
	Role string `json:"role,omitempty"`
	// LinkRole comes from share-link-look and share-link-accept only: what the
	// link gives, when you have the artifact already with less. Your role stays;
	// its owner can change it.
	LinkRole string `json:"link_role,omitempty"`
	// Title is empty on a request until you ask for it (Show title). A page
	// that is off or has ended has no title, version or link.
	Title     string `json:"title,omitempty"`
	Version   int    `json:"version,omitempty"`
	Link      string `json:"link,omitempty"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// SharedQuery narrows Shared with you to one sender (Filter → From).
type SharedQuery struct {
	From string `json:"from,omitempty"`
	// Pages also asks for public pages you were told about; without it only
	// copies are listed, as before v0.3.9.
	Pages bool `json:"pages,omitempty"`
	// What is a comma-separated list of the rows you want: copy, page and
	// original. Words a server doesn't know are passed over. It goes before
	// Pages; a server before v0.3.10 reads only Pages.
	What string `json:"what,omitempty"`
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

// ShareTitle is a request's title, shown only when you ask (Show title).
type ShareTitle struct {
	Title string `json:"title"`
}

// ShareDecisionInput answers a share request.
type ShareDecisionInput struct {
	Decision string `json:"decision"`
	// Reason is why, for Block and report: the admins read it with the
	// report. Optional; ignored for the other answers.
	Reason string `json:"reason,omitempty"`
	// As is the handle the app showed ("The others there will see you as"),
	// for the two accepts: see SendInput.As.
	As string `json:"as,omitempty"`
}

// ShareReportInput is why a person reports a copy sent to them: the admins
// read it with the report. Optional.
type ShareReportInput struct {
	Reason string `json:"reason,omitempty"`
	// Version is the version of the copy the person had open.
	Version int `json:"version,omitempty"`
}
