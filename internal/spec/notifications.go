package spec

// NotificationSettings are what the owner chose to be told about.
// Shared-with-you and new sign-ins always notify; share requests from people
// you haven't accepted never do.
type NotificationSettings struct {
	Question bool `json:"question"` // when an agent asks a question
	Review   bool `json:"review"`   // when an agent wants your OK
	Request  bool `json:"request"`  // when an agent wants to read, edit or publish something of yours
	Publish  bool `json:"publish"`  // when an agent publishes something
	// Shows is what a notification shows: "nothing" personal, "who" (the
	// agent or person, and the computer; the default) or "everything" (the
	// question or the title too).
	Shows string `json:"shows,omitempty"`
	// ShowsRev grows with every choice of what notifications show, from any
	// app. notification-settings-set ignores it.
	ShowsRev int64 `json:"shows_rev,omitempty"`
	// PrivateTitles is the older form of Shows: off is "everything". An app
	// that knows only this one may leave Shows out or send it back unchanged.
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

// NotificationSettingsChange changes only the choices it names; the ones left
// out stay as they are on the server.
type NotificationSettingsChange struct {
	Question *bool   `json:"question,omitempty"`
	Review   *bool   `json:"review,omitempty"`
	Request  *bool   `json:"request,omitempty"`
	Publish  *bool   `json:"publish,omitempty"`
	Shows    *string `json:"shows,omitempty"`
	// ShowsRev is the shows_rev that a choice of Shows was made on. When it
	// moved since, a choice that shows more is refused (409, "stale"), with
	// the settings as they are in the error. One that shows less is taken.
	ShowsRev      *int64            `json:"shows_rev,omitempty"`
	PrivateTitles *bool             `json:"private_titles,omitempty"`
	Quiet         *QuietHoursChange `json:"quiet,omitempty"`
}

// QuietHoursChange changes only the parts of the quiet hours it names.
type QuietHoursChange struct {
	On       *bool   `json:"on,omitempty"`
	Start    *string `json:"start,omitempty"`
	End      *string `json:"end,omitempty"`
	TimeZone *string `json:"tz,omitempty"`
}
