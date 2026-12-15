package spec

// What a notification is about. The kind is all a push relay ever carries
// besides an id and a count (ADR-0016): the app shows a fixed sentence for
// the kind and fetches the details from the server itself.
const (
	NotifyQuestion = "question" // an agent asks a question
	NotifyReview   = "review"   // an agent wants your OK, posted work or finished
	NotifyRequest  = "request"  // an agent wants to read or publish something of yours
	NotifyPublish  = "publish"  // an agent published something
	NotifyShared   = "shared"   // an accepted contact shared something with you
	NotifyDevice   = "device"   // a new sign-in to your account
	NotifySummary  = "summary"  // what arrived during quiet hours, when they end
	NotifyTest     = "test"     // Settings → Send a test notification
)

// NotifyKinds are every kind a notification can have.
var NotifyKinds = []string{NotifyQuestion, NotifyReview, NotifyRequest, NotifyPublish, NotifyShared, NotifyDevice, NotifySummary, NotifyTest}

// Events that notify besides the library's (ADR-0016).
const (
	EventSignedIn      = "access.signed_in" // someone signed in to the account on a new device (R53)
	EventCopyShared    = "copy.shared"      // an accepted contact shared something with you (R39)
	EventCopyPublished = "copy.published"   // an agent published a copy of its own work (R29)
)

// NotificationSettings are what the owner chose to be told about (ADR-0016).
// Shared-with-you and new sign-ins always notify; share requests from people
// you haven't accepted never do.
type NotificationSettings struct {
	Question bool `json:"question"` // when an agent asks a question
	Review   bool `json:"review"`   // when an agent wants your OK
	Request  bool `json:"request"`  // when an agent wants to read or publish something of yours
	Publish  bool `json:"publish"`  // when an agent publishes something
	// PrivateTitles keeps agent text off lock screens: notifications say
	// "Claude Code asks a question", never what it wrote. On by default.
	PrivateTitles bool       `json:"private_titles"`
	Quiet         QuietHours `json:"quiet"`
}

// QuietHours hold notifications back between Start and End in the owner's
// time zone; one summary goes out when they end.
type QuietHours struct {
	On       bool   `json:"on"`
	Start    string `json:"start"` // "22:00"
	End      string `json:"end"`   // "07:00"
	TimeZone string `json:"tz"`    // IANA name, e.g. "Europe/Berlin"
}
