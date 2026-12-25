package notifydomain

import (
	"fmt"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Preferences are what the owner chose to be told about, stored
// as JSON. Shared-with-you, takedowns and new sign-ins always notify; share requests
// from people you haven't accepted never do.
type Preferences struct {
	Question bool `json:"question"` // when an agent asks a question
	Review   bool `json:"review"`   // when an agent wants your OK
	Request  bool `json:"request"`  // when an agent wants to read, edit or publish something of yours
	Publish  bool `json:"publish"`  // when an agent publishes something
	// PrivateTitles keeps agent text off lock screens. On by default.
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

// PreferencesChange changes only the preferences it names.
type PreferencesChange struct {
	Question, Review, Request, Publish, PrivateTitles *bool
	Quiet                                             QuietHoursChange
}

// QuietHoursChange changes only the parts of the quiet hours it names.
type QuietHoursChange struct {
	On                   *bool
	Start, End, TimeZone *string
}

// With is p with c's changes.
func (p Preferences) With(c PreferencesChange) Preferences {
	set(&p.Question, c.Question)
	set(&p.Review, c.Review)
	set(&p.Request, c.Request)
	set(&p.Publish, c.Publish)
	set(&p.PrivateTitles, c.PrivateTitles)
	set(&p.Quiet.On, c.Quiet.On)
	set(&p.Quiet.Start, c.Quiet.Start)
	set(&p.Quiet.End, c.Quiet.End)
	set(&p.Quiet.TimeZone, c.Quiet.TimeZone)
	return p
}

func set[T any](to, from *T) {
	if from != nil {
		*to = *from
	}
}

// DefaultPreferences notify every kind, with private titles on and quiet
// hours off (22:00 to 07:00 once turned on).
func DefaultPreferences() Preferences {
	return Preferences{Question: true, Review: true, Request: true, Publish: true, PrivateTitles: true,
		Quiet: QuietHours{Start: "22:00", End: "07:00", TimeZone: "UTC"}}
}

// Settings are Preferences checked and ready to ask: which kinds notify and
// whether it is quiet now.
type Settings struct {
	Preferences
	loc        *time.Location
	start, end int // minutes after midnight
}

// NewSettings checks p. Quiet hours need two different times as HH:MM and a
// time zone this server knows; an empty zone is UTC.
func NewSettings(p Preferences) (Settings, error) {
	if p.Quiet.TimeZone == "" {
		p.Quiet.TimeZone = "UTC"
	}
	loc, err := time.LoadLocation(p.Quiet.TimeZone)
	if err != nil || strings.EqualFold(p.Quiet.TimeZone, "Local") {
		return Settings{}, kernel.Invalid("unknown time zone %q", p.Quiet.TimeZone).WithFix("use an IANA name such as Europe/Berlin")
	}
	start, okStart := clockMinutes(p.Quiet.Start)
	end, okEnd := clockMinutes(p.Quiet.End)
	if !okStart || !okEnd {
		return Settings{}, kernel.Invalid("quiet hours must be times like 22:00 and 07:00")
	}
	if p.Quiet.On && start == end {
		return Settings{}, kernel.Invalid("quiet hours must start and end at different times")
	}
	return Settings{Preferences: p, loc: loc, start: start, end: end}, nil
}

// Wants reports whether a notification of this kind goes out at all. Kinds
// without a switch (shared with you, new sign-in, summary, test) always do.
func (s Settings) Wants(kind string) bool {
	switch kind {
	case KindQuestion:
		return s.Question
	case KindReview:
		return s.Review
	case KindRequest:
		return s.Request
	case KindPublish:
		return s.Publish
	}
	return true
}

// QuietAt reports whether quiet hours hold notifications back at t. Hours
// that cross midnight (22:00 to 07:00) are quiet from the start and before
// the end; the end minute itself is no longer quiet.
func (s Settings) QuietAt(t time.Time) bool {
	if !s.Quiet.On {
		return false
	}
	local := t.In(s.loc)
	m := local.Hour()*60 + local.Minute()
	if s.start < s.end {
		return m >= s.start && m < s.end
	}
	return m >= s.start || m < s.end
}

// clockMinutes parses "HH:MM" as minutes after midnight.
func clockMinutes(v string) (int, bool) {
	var h, m int
	if len(v) != 5 || v[2] != ':' {
		return 0, false
	}
	if _, err := fmt.Sscanf(v, "%02d:%02d", &h, &m); err != nil || h > 23 || m > 59 || h < 0 || m < 0 {
		return 0, false
	}
	return h*60 + m, true
}
