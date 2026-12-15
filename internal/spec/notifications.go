package spec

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
