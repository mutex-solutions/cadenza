// Package keyuse lets an agent's program use a key without giving the agent
// the key. The agent's computer asks, the owner answers from their phone or
// browser, and the server carries the answer between them. It can't read it:
// the key is sealed for that computer.
//
// The server believes nobody about a request but the computer that signed it.
// No timer decides a state: every call first settles the requests of the
// computer it is about, holding that computer's lock.
package keyuse

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	// maxSkew is how far a computer's clock may be from the server's.
	maxSkew = 2 * time.Minute
	// maxStatement is as many bytes as a computer's statement of who it is may
	// have. It has a user's name in it, and is kept.
	maxStatement = 4096
)

// Deps are what the service needs.
type Deps struct {
	Store Store
	Clock kernel.Clock
	Push  Push // nil tells nobody
	// Server is this server's address, as keywire.CanonicalHTTPS has it.
	Server string
}

// Service answers the calls about keys.
type Service struct {
	store  Store
	clock  kernel.Clock
	push   Push
	server string
}

// NewService returns the service.
func NewService(d Deps) *Service {
	return &Service{store: d.Store, clock: d.Clock, push: d.Push, server: d.Server}
}

// Ask stores a request that the agent's computer signed, and tells the owner.
// Asking the same again answers how it stands; asking for a name that the
// session has an open request for answers busy, and which.
func (s *Service) Ask(ctx context.Context, a Agent, request, sig string) (KeyState, error) {
	r, err := s.requestOf(a, request)
	if err != nil {
		return KeyState{}, err
	}
	var out KeyState
	var tell []string // the sign-ins to tell of a new request
	err = s.locked(ctx, a.Computer, func(c *computer) (refused, err error) {
		if err := c.sessionLive(ctx, a); err != nil {
			return nil, err
		}
		if refused := c.mayAsk(r.Helper, request, sig); refused != nil {
			return refused, nil
		}
		out, refused, err = c.known(ctx, a, r, request)
		if refused != nil || err != nil || out.State != "" {
			return refused, err
		}
		if !fresh(r.Asked, c.now) || !c.now.Before(time.Unix(r.Deadline, 0)) {
			return stale(), nil
		}
		if refused := keydomain.Full(c.open, a.SessionID, c.now); refused != nil {
			return refused, nil
		}
		if refused, err := c.waits(ctx, a.SessionID); refused != nil || err != nil {
			return refused, err
		}
		q := keydomain.NewRequest(c.helper, a.SessionID, r, request, sig, c.now)
		out, tell = KeyState{State: string(q.State)}, c.toTell(r)
		return nil, c.AddKeyRequest(ctx, q)
	})
	if err != nil {
		return KeyState{}, err
	}
	if s.push != nil && len(tell) > 0 {
		s.push.KeyRequested(ctx, a.Owner, r.ID, tell)
	}
	return out, nil
}

// toTell are the sign-ins that hear of a new request: none while another
// session waits for the same, for they heard of that.
func (c *computer) toTell(r keywire.Request) []string {
	if slices.ContainsFunc(c.open, func(o *keydomain.Request) bool { return o.Same(r) }) {
		return nil
	}
	return slices.Clone(c.helper.ApprovedBy)
}

// requestOf reads an agent's request, which has to be about this server and
// the agent's own account, computer and session.
func (s *Service) requestOf(a Agent, request string) (keywire.Request, error) {
	r, err := keywire.ParseRequest([]byte(request))
	if err == nil && !kernel.HasPrefix(r.ID, "kr") {
		err = keywire.ErrMalformed
	}
	if err != nil {
		return r, unread(err)
	}
	if (keywire.Context{Server: r.Server, Account: r.Account, Machine: r.Machine}) != s.Context(a.Computer) {
		return r, elsewhere()
	}
	if (r.Session != a.SessionID && r.Session != a.External) || !strings.EqualFold(r.Agent, a.Name) {
		return r, kernel.Invalid("the request names another agent or session").WithFix("ask from the session that needs the key")
	}
	return r, nil
}

// mayAsk is nil when the owner allows the computer and it signed the request.
func (c *computer) mayAsk(helper, request, sig string) error {
	if err := c.helper.MayAsk(); err != nil {
		return err
	}
	if helper != c.helper.ID {
		return badSignature()
	}
	return signedBy(c.helper.Key, keywire.PrefixRequest, request, sig)
}

// waits is why the session or its computer has to wait before it asks again.
func (c *computer) waits(ctx context.Context, sessionID string) (refused, err error) {
	past, err := c.SessionKeyRequests(ctx, c.Owner, sessionID)
	if err != nil {
		return nil, err
	}
	if refused := keydomain.Waits(past, c.now); refused != nil {
		return refused, nil
	}
	here, err := c.KeyRequestsSince(ctx, c.Owner, c.MachineID, c.now.Add(-keydomain.CountedFor))
	if err != nil {
		return nil, err
	}
	return keydomain.WaitsHere(here, c.now), nil
}

// known is how the same request stands, if it was asked before: whoever lost
// the answer may ask late. It is also the open one that holds the name.
func (c *computer) known(ctx context.Context, a Agent, r keywire.Request, body string) (out KeyState, refused, err error) {
	old, err := c.KeyRequestOfHelper(ctx, r.ID)
	if err == nil {
		if old.Body != body { // which names the account and the computer
			return out, kernel.Conflict("another request has this id").WithFix("ask again"), nil
		}
		return KeyState{State: string(old.State)}, nil, nil
	}
	if !kernel.Is(err, kernel.KindNotFound) {
		return out, nil, err
	}
	for _, q := range c.open {
		if q.SessionID == a.SessionID && q.Name == r.Name {
			return KeyState{State: keywire.Busy, ID: q.ID}, nil, nil
		}
	}
	return out, nil, nil
}

// Grants are the session's open requests, and of each other name the last.
func (s *Service) Grants(ctx context.Context, a Agent) ([]keywire.Grant, error) {
	past, err := s.pastOf(ctx, a)
	if err != nil {
		return nil, err
	}
	at := map[string]int{}
	out := []keywire.Grant{}
	for _, p := range past {
		g := keywire.Grant{ID: p.ID, Name: p.Name, Method: p.Method, Site: p.Site, State: string(p.State), Result: p.Result, Until: unix(p.ExpiresAt)}
		if i, seen := at[p.Name]; !seen {
			at[p.Name] = len(out)
			out = append(out, g)
		} else if p.State != keydomain.RequestClosed {
			out[i] = g
		}
	}
	return out, nil
}

// pastOf reads a session's requests as they stand now. It takes the
// computer's lock only where one of them has to be closed first, so that
// reading keeps nobody's answer or Stop waiting.
func (s *Service) pastOf(ctx context.Context, a Agent) (past []keydomain.Past, err error) {
	stands, err := s.stands(ctx, a.Computer)
	if err != nil {
		return nil, err
	}
	if stands {
		return s.store.SessionKeyRequests(ctx, a.Owner, a.SessionID)
	}
	err = s.locked(ctx, a.Computer, func(c *computer) (refused, err error) {
		if c.helper == nil {
			return nil, errNothingOpen
		}
		past, err = c.SessionKeyRequests(ctx, a.Owner, a.SessionID)
		return nil, err
	})
	if errors.Is(err, errNothingOpen) {
		return nil, nil
	}
	return past, err
}

// unix is t in the seconds of the messages, 0 for none.
func unix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

// Answer keeps the owner's sealed key until its computer fetches it.
func (s *Service) Answer(ctx context.Context, p Person, id string, in Answer) (KeyState, error) {
	return s.decided(ctx, p.Owner, id, s.signedIn(ctx, p), func(c *computer, q *keydomain.Request) (refused, err error) {
		return q.Answer(in.Sealed, in.Duration, p.SignIn, c.now), nil
	})
}

// Done, Refuse and Stop only take away, so they don't look at the sign-in again.

// Done closes a request for a passkey: the owner signed in themselves.
func (s *Service) Done(ctx context.Context, owner kernel.OwnerID, id string) (KeyState, error) {
	return s.decide(ctx, owner, id, func(c *computer, q *keydomain.Request) error { return q.Done(c.now) })
}

// Refuse closes a request without a key.
func (s *Service) Refuse(ctx context.Context, owner kernel.OwnerID, id string) (KeyState, error) {
	return s.decide(ctx, owner, id, func(c *computer, q *keydomain.Request) error { return q.Refuse(c.now) })
}

// Stop ends the use of a key: no start is allowed after it, and what runs
// hears of it at its computer's next check. That goes also for the one program
// of a key that was given once.
func (s *Service) Stop(ctx context.Context, owner kernel.OwnerID, id string) (KeyState, error) {
	return s.decided(ctx, owner, id, nothingFirst, func(c *computer, q *keydomain.Request) (refused, err error) {
		if q.Result == keywire.Consumed {
			runs, err := c.KeyRuns(ctx, owner, []string{id}, false)
			if err != nil {
				return nil, err
			}
			if r := runs[id]; len(r) > 0 && !r[len(r)-1].Over() {
				q.StopUsed()
				return nil, nil
			}
		}
		return q.Stop(c.now), nil
	})
}

func (s *Service) decide(ctx context.Context, owner kernel.OwnerID, id string, do func(c *computer, q *keydomain.Request) error) (KeyState, error) {
	return s.decided(ctx, owner, id, nothingFirst, func(c *computer, q *keydomain.Request) (refused, err error) { return do(c, q), nil })
}

func (s *Service) decided(ctx context.Context, owner kernel.OwnerID, id string, first func(Repo) error, do func(c *computer, q *keydomain.Request) (refused, err error)) (KeyState, error) {
	q, err := s.store.KeyRequest(ctx, owner, id)
	if err != nil {
		return KeyState{}, err
	}
	var out KeyState
	err = s.change(ctx, q, first, func(c *computer, q *keydomain.Request) (refused, err error) {
		if refused, err := do(c, q); refused != nil || err != nil {
			return refused, err
		}
		out = KeyState{State: string(q.State)}
		return nil, nil
	})
	if err != nil {
		return KeyState{}, err
	}
	return out, nil
}

// change runs do on the settled request that found names, and stores what it
// did. do changes nothing of a request it refuses, and of a closed one only
// that its use was stopped.
func (s *Service) change(ctx context.Context, found *keydomain.Request, first func(Repo) error, do func(c *computer, q *keydomain.Request) (refused, err error)) error {
	return s.lockedAfter(ctx, Computer{found.Owner, found.MachineID}, first, func(c *computer) (refused, err error) {
		q, err := c.request(ctx, found.ID)
		if err != nil {
			return nil, err
		}
		state, result, polled := q.State, q.Result, q.PolledAt
		if refused, err := do(c, q); refused != nil || err != nil {
			return refused, err
		}
		if q.State == state && q.Result == result && q.PolledAt.Equal(polled) {
			return nil, nil
		}
		return nil, c.SaveKeyRequest(ctx, q)
	})
}

// request finds one of the computer's requests, as it is under the lock.
func (c *computer) request(ctx context.Context, id string) (*keydomain.Request, error) {
	for _, q := range c.open {
		if q.ID == id {
			return q, nil
		}
	}
	return c.KeyRequest(ctx, c.Owner, id)
}

// sessionLive is an error, which undoes everything, for a session that ended
// since the call was let in.
func (c *computer) sessionLive(ctx context.Context, a Agent) error {
	live, err := c.SessionLiveSince(ctx, a.Owner, a.SessionID, time.Time{})
	if err == nil && !live {
		return kernel.Unauthorized("this agent session ended or its computer was removed").WithFix("start a new session")
	}
	return err
}
