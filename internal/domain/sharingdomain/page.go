package sharingdomain

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// MaxPageName is the longest name of a public page, in characters.
const MaxPageName = 80

// maxPageLife is the furthest end a public page may have.
const maxPageLife = 10 * 365 * 24 * time.Hour

// Page is whether a public page opens: until its end, while it is switched
// on. The zero Page is on and never ends.
type Page struct {
	EndsAt time.Time // zero: never
	OffAt  time.Time // when it was switched off; zero: it is on
}

// PageChange sets a page; nil fields stay as they are.
type PageChange struct {
	On *bool
	// EndsAt is in Unix milliseconds; 0 is never.
	EndsAt *int64
	// EndsInDays goes before EndsAt: days from now, 0 for never.
	EndsInDays *int
}

// InDays is that many days from now. Far more than anything may last stays far,
// and does not run over.
func InDays(days int, now time.Time) time.Time {
	const far = 100 * 365
	return now.Add(time.Duration(max(-far, min(days, far))) * 24 * time.Hour).UTC().Truncate(time.Millisecond)
}

// Ended reports whether the page's end has passed.
func (p Page) Ended(now time.Time) bool { return !p.EndsAt.IsZero() && !now.Before(p.EndsAt) }

// Shut reports whether nobody can open the page: it is off, or it ended.
func (p Page) Shut(now time.Time) bool { return !p.OffAt.IsZero() || p.Ended(now) }

// Set applies c. A new end must lie ahead; the one the page has may be sent
// again, also once it has passed.
func (p *Page) Set(c PageChange, now time.Time) error {
	if c.EndsAt != nil || c.EndsInDays != nil {
		end, err := c.end(now)
		if err != nil {
			return err
		}
		if !end.IsZero() && !end.Equal(p.EndsAt) && (!end.After(now) || end.After(now.Add(maxPageLife))) {
			return kernel.Invalid("the end must be between now and ten years from now").
				WithFix("choose a later end, or 0 for never")
		}
		p.EndsAt = end
	}
	if c.On != nil {
		switch {
		case *c.On:
			p.OffAt = time.Time{}
		case p.OffAt.IsZero():
			p.OffAt = now
		}
	}
	return nil
}

// end is the end c asks for.
func (c PageChange) end(now time.Time) (time.Time, error) {
	switch {
	case c.EndsInDays == nil:
		return pageEnd(*c.EndsAt)
	case *c.EndsInDays == 0:
		return time.Time{}, nil
	}
	return InDays(*c.EndsInDays, now), nil
}

func pageEnd(ms int64) (time.Time, error) {
	if ms < 0 {
		return time.Time{}, kernel.Invalid("the end can't be negative").WithFix("use 0 for never")
	}
	if ms == 0 {
		return time.Time{}, nil
	}
	return time.UnixMilli(ms).UTC(), nil
}
