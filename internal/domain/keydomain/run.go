package keydomain

import (
	"slices"
	"time"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	// MaxKept is how many starts of a request keep their time, result and
	// command. Later ones are only counted.
	MaxKept   = 100
	maxStarts = 1000
	// silentFor is how long a running command counts as running after its
	// computer last said so.
	silentFor = 90 * time.Second
)

// Starts is what a request's earlier starts mean for the next one.
type Starts struct {
	Total     int64
	Last      int64 // the highest number
	Kept      int   // how many there are, counted to MaxKept
	Automatic bool  // the approved command itself was among those
}

// Start allows one start of a live request, and uses up a key given once. What
// it refuses changes nothing.
func (q *Request) Start(s keywire.Statement, had Starts, now time.Time) error {
	if q.State != RequestLive {
		return over()
	}
	if had.Total >= maxStarts {
		return kernel.Conflict("this key has reached its limit of starts").WithReason(kernel.ReasonStartLimit).WithFix("ask again for what you want to run")
	}
	if s.Attempt <= had.Last {
		return kernel.Conflict("this start was asked for before").WithFix("never ask for the same start twice")
	}
	if s.Method != q.Method {
		return notApproved()
	}
	if s.Kind == keywire.Automatic {
		if err := q.automatic(s, had, now); err != nil {
			return err
		}
	} else if s.Kind != keywire.Run || q.Duration == keywire.Once {
		return notApproved()
	}
	if q.Duration == keywire.Once {
		q.close(keywire.Consumed, now)
	}
	return nil
}

// automatic is nil for the one start of exactly what the owner saw, within a
// minute after the computer fetched the key.
func (q *Request) automatic(s keywire.Statement, had Starts, now time.Time) error {
	if had.Automatic || had.Kept >= MaxKept || !now.Before(q.PickedAt.Add(launchFor)) {
		return kernel.Conflict("the approved start is used up").WithFix("run the command again by its key's name, or ask again")
	}
	r, err := q.plan()
	if err != nil {
		return err
	}
	if s.Program != r.Program || s.Folder != r.Folder || !slices.Equal(s.Argv, r.Argv) {
		return notApproved()
	}
	return nil
}

func notApproved() error {
	return kernel.Forbidden("your human didn't approve this start").WithFix("ask again for what you want to run")
}

// Run is one allowed start of a request and what its computer said of it. It
// belongs to the request, not to a sign-in.
type Run struct {
	Owner     kernel.OwnerID
	RequestID string
	Attempt   int64
	Kind      string
	// Argv, Program and Folder are empty where the command isn't kept: for a
	// short key, a page that was filled, or after the first MaxKept.
	Argv            []string
	Program, Folder string
	Cut             bool // only the start of a long command is kept

	AuthorizedAt, ReportedAt time.Time
	// Launched: the program ran, or something was written on the page.
	Launched  bool
	Result    string
	Code      int
	Reason    string // a word of a fixed list
	Submitted bool   // the browser was seen to send the filled form to the site
}

// NewRun is the start s that was just allowed.
func NewRun(q *Request, s keywire.Statement, had Starts, now time.Time) Run {
	r := Run{Owner: q.Owner, RequestID: q.ID, Attempt: s.Attempt, Kind: s.Kind, AuthorizedAt: now, Result: keywire.Unknown}
	if had.Kept < MaxKept {
		r.Argv, r.Program, r.Folder = s.Argv, s.Program, s.Folder
		r.Shorten(keywire.MaxCommand)
	}
	return r
}

// Text is how many bytes the command has, each part of it counted with one more.
func (r *Run) Text() int {
	n := len(r.Program) + len(r.Folder)
	for _, a := range r.Argv {
		n += len(a) + 1
	}
	return n
}

// Shorten cuts a command that has more than limit bytes, and says so in Cut.
// The two paths keep up to an eighth of the limit each, the command the rest.
func (r *Run) Shorten(limit int) {
	if r.Text() <= limit {
		return
	}
	r.Cut = true
	r.Program, r.Folder = startOf(r.Program, limit/8), startOf(r.Folder, limit/8)
	left := limit - len(r.Program) - len(r.Folder)
	for i, a := range r.Argv {
		if left -= len(a) + 1; left < 0 {
			r.Argv = append(slices.Clone(r.Argv[:i]), startOf(a, left+len(a)))
			return
		}
	}
}

// startOf is as much of s as fits into limit bytes, in whole letters.
func startOf(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	limit = max(limit, 0)
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit]
}

// Report takes what the computer says of the start, and says whether that is
// new. The first final word stays, and nothing makes a start that was seen to
// use the key into one that didn't. Only that the browser kept what was filled
// in may still come: that shows once it has ended. The address of another page
// than the approved one, which older helpers send, is not kept: a page can put
// into its own address what was filled into it.
func (r *Run) Report(s keywire.Statement, now time.Time) (changed bool) {
	if s.Reason == keywire.BrowserKept && r.Launched && (r.Result == keywire.Worked || r.Result == keywire.Failed) && r.Reason != s.Reason {
		r.Reason = s.Reason
		return true
	}
	if r.Over() || r.Launched && s.Result == keywire.DidNotRun {
		return false
	}
	r.Launched = s.Result != keywire.DidNotRun
	r.Result, r.Code, r.Reason, r.Submitted, r.ReportedAt = s.Result, s.Status, s.Reason, s.Submitted, now
	return true
}

// Over reports whether the computer said how the start ended.
func (r *Run) Over() bool { return r.Result != keywire.Unknown && r.Result != keywire.Running }

// RunningSince is after when a computer has to have said that a command runs,
// for it to count as running at now.
func RunningSince(now time.Time) time.Time { return now.Add(-silentFor) }

// Standing is the result as it is at now: a command nobody hears of any more
// has none.
func (r *Run) Standing(now time.Time) string {
	if r.Result == keywire.Running && !r.ReportedAt.After(RunningSince(now)) {
		return keywire.Unknown
	}
	return r.Result
}
