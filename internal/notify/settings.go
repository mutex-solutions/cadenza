package notify

import (
	"fmt"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Settings are the owner's notification choices (ADR-0016), checked and
// ready to ask: which kinds notify and whether it is quiet now.
type Settings struct {
	spec.NotificationSettings
	loc        *time.Location
	start, end int // minutes after midnight
}

// DefaultSettings notify every kind, with private titles on and quiet hours
// off (22:00 to 07:00 once turned on).
func DefaultSettings() spec.NotificationSettings {
	return spec.NotificationSettings{Question: true, Review: true, Request: true, Publish: true, PrivateTitles: true,
		Quiet: spec.QuietHours{Start: "22:00", End: "07:00", TimeZone: "UTC"}}
}

// NewSettings checks in. Quiet hours need two different times as HH:MM and
// a time zone this server knows; an empty zone is UTC.
func NewSettings(in spec.NotificationSettings) (Settings, error) {
	if in.Quiet.TimeZone == "" {
		in.Quiet.TimeZone = "UTC"
	}
	loc, err := time.LoadLocation(in.Quiet.TimeZone)
	if err != nil || strings.EqualFold(in.Quiet.TimeZone, "Local") {
		return Settings{}, kernel.Invalid("unknown time zone %q", in.Quiet.TimeZone).WithFix("use an IANA name such as Europe/Berlin")
	}
	start, okStart := clockMinutes(in.Quiet.Start)
	end, okEnd := clockMinutes(in.Quiet.End)
	if !okStart || !okEnd {
		return Settings{}, kernel.Invalid("quiet hours must be times like 22:00 and 07:00")
	}
	if in.Quiet.On && start == end {
		return Settings{}, kernel.Invalid("quiet hours must start and end at different times")
	}
	return Settings{NotificationSettings: in, loc: loc, start: start, end: end}, nil
}

// Wants reports whether a notification of this kind goes out at all.
// Kinds without a switch (shared with you, new sign-in, summary, test)
// always do.
func (s Settings) Wants(kind string) bool {
	switch kind {
	case spec.NotifyQuestion:
		return s.Question
	case spec.NotifyReview:
		return s.Review
	case spec.NotifyRequest:
		return s.Request
	case spec.NotifyPublish:
		return s.Publish
	}
	return true
}

// QuietAt reports whether quiet hours hold notifications back at t. Hours
// that cross midnight (22:00 to 07:00) are quiet before the end and from
// the start; the end minute itself is no longer quiet.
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
	if len(v) != 5 {
		return 0, false
	}
	if _, err := fmt.Sscanf(v, "%02d:%02d", &h, &m); err != nil || h > 23 || m > 59 || h < 0 || m < 0 {
		return 0, false
	}
	return h*60 + m, true
}
