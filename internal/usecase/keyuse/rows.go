package keyuse

import (
	"context"
	"errors"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
)

const (
	// maxHistory and maxListed are how many requests that are over an
	// account's list has, and about how many letters it comes to. The open
	// ones, and those with a command that still runs, are always in it. The apps read it again every few seconds.
	maxHistory = 200
	maxListed  = 1 << 20
	// aRun is about what a start without its command takes in the list.
	aRun = 200
	// maxCommands is how many letters of commands one request shows whole: the
	// newest. Of each older one there is a line.
	maxCommands = 128 << 10
	aLine       = 200
)

// Requests are the account's requests: those that wait for the owner, then the
// others, the newest first. Their starts come without the commands, which only
// Request has.
func (s *Service) Requests(ctx context.Context, p Person) ([]RequestRow, error) {
	open, err := s.store.KeyComputers(ctx, p.Owner)
	if err != nil {
		return nil, err
	}
	if len(open) == 0 {
		return s.rows(ctx, s.store, p)
	}
	var out []RequestRow
	err = s.store.InTx(ctx, func(r Repo) error {
		for _, id := range open {
			c, err := s.settled(ctx, r, Computer{p.Owner, id})
			if err != nil {
				return err
			}
			// The account may have been deleted since KeyComputers. Roll
			// back its lock rather than leaving a row for a missing account.
			if c.helper == nil {
				return errNothingOpen
			}
		}
		out, err = s.rows(ctx, r, p)
		return err
	})
	if errors.Is(err, errNothingOpen) {
		return s.rows(ctx, s.store, p)
	}
	return out, err
}

func (s *Service) rows(ctx context.Context, r Repo, p Person) ([]RequestRow, error) {
	all, err := r.KeyRequests(ctx, p.Owner, maxHistory)
	if err != nil {
		return nil, err
	}
	running, err := r.RunningKeyRequests(ctx, p.Owner, keydomain.RunningSince(s.clock.Now()))
	if err != nil {
		return nil, err
	}
	for _, id := range running {
		if slices.ContainsFunc(all, func(q *keydomain.Request) bool { return q.ID == id }) {
			continue
		}
		q, err := r.KeyRequest(ctx, p.Owner, id)
		if err != nil {
			return nil, err
		}
		all = append(all, q) // older than all that are over there
	}
	slices.SortStableFunc(all, func(a, b *keydomain.Request) int { return b.AskedAt.Compare(a.AskedAt) })
	ids := make([]string, len(all))
	for i, q := range all {
		ids[i] = q.ID
	}
	counts, err := r.KeyRunCounts(ctx, p.Owner, ids)
	if err != nil {
		return nil, err
	}
	size := int64(0)
	all = slices.DeleteFunc(all, func(q *keydomain.Request) bool {
		n := counts[q.ID]
		size += int64(len(q.Body)) + aRun*min(n.Confirmed+n.Unknown+n.DidNotRun, keydomain.MaxKept)
		return size > maxListed && !q.Open() && !slices.Contains(running, q.ID)
	})
	slices.SortStableFunc(all, func(a, b *keydomain.Request) int { return waitsFirst(a) - waitsFirst(b) })
	return s.fill(ctx, r, p, all, counts, false)
}

func waitsFirst(q *keydomain.Request) int {
	if q.State == keydomain.RequestWaiting {
		return 0
	}
	return 1
}

// Request is one request of the account.
func (s *Service) Request(ctx context.Context, p Person, id string) (RequestRow, error) {
	found, err := s.store.KeyRequest(ctx, p.Owner, id)
	if err != nil {
		return RequestRow{}, err
	}
	var out []RequestRow
	err = s.change(ctx, found, nothingFirst, func(c *computer, q *keydomain.Request) (refused, err error) {
		counts, err := c.KeyRunCounts(ctx, p.Owner, []string{id})
		if err == nil {
			out, err = s.fill(ctx, c.Repo, p, []*keydomain.Request{q}, counts, true)
		}
		if err == nil {
			shorten(out[0].Runs)
		}
		return nil, err
	})
	if err != nil {
		return RequestRow{}, err
	}
	return out[0], nil
}

// shorten leaves the newest commands whole, and a line of each older one.
func shorten(runs []keydomain.Run) {
	left := maxCommands
	for i := len(runs) - 1; i >= 0; i-- {
		if left -= runs[i].Text(); left < 0 {
			runs[i].Shorten(aLine)
		}
	}
}

// fill makes the rows of requests of which nothing is missing but their
// starts and their computers.
func (s *Service) fill(ctx context.Context, r Repo, p Person, all []*keydomain.Request, counts map[string]RunCounts, commands bool) ([]RequestRow, error) {
	computers := map[string]identity{}
	var started []string
	for _, q := range all {
		if _, known := computers[q.MachineID]; !known {
			who, err := s.whose(ctx, r, p.Owner, q.MachineID)
			if err != nil {
				return nil, err
			}
			computers[q.MachineID] = who
		}
		if _, ran := counts[q.ID]; ran && !computers[q.MachineID].gone(q) {
			started = append(started, q.ID)
		}
	}
	runs, err := r.KeyRuns(ctx, p.Owner, started, commands)
	if err != nil {
		return nil, err
	}
	out := make([]RequestRow, len(all))
	now := s.clock.Now()
	for i, q := range all {
		who := computers[q.MachineID]
		out[i] = RequestRow{ID: q.ID, Machine: q.MachineID, Name: who.name, HelperID: who.id, User: who.user, Gone: who.removed, Removed: who.gone(q), State: string(q.State), Result: q.Result,
			Mine: p.SignIn != "" && q.AnsweredBy == p.SignIn, Asked: q.AskedAt, Given: q.GivenAt, Until: q.ExpiresAt, Closed: q.ClosedAt, Duration: q.Duration,
			Counts: counts[q.ID]}
		if out[i].Removed {
			continue // nobody can check any more who asked, so nothing says what
		}
		out[i].Request, out[i].Sig, out[i].Runs = q.Body, q.Sig, runs[q.ID]
		for j := range out[i].Runs {
			out[i].Runs[j].Result = out[i].Runs[j].Standing(now)
		}
	}
	return out, nil
}

// gone reports whether the identity that asked isn't the computer's any more.
func (i identity) gone(q *keydomain.Request) bool { return i.removed || i.key != q.Key }
