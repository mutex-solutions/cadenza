// Package keyuse lets an agent's program use a key without giving the agent
// the key. The helper on the agent's computer asks, the owner answers from
// their phone or browser, and the server carries the answer between them. It
// can't read it: the key is sealed for the helper.
//
// The server believes nobody about a request but the helper that signed it.
// No timer decides a state: every call first settles the requests of the
// computer it is about, holding that computer's lock.
package keyuse

import (
	"context"
	"crypto/ed25519"
	"errors"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	// maxSkew is how far a helper's clock may be from the server's.
	maxSkew = 2 * time.Minute
	// maxStatement is as many bytes as a request may have. A helper's
	// statement of who it is has a user's name in it, and is kept.
	maxStatement = 4096
	// maxHistory is how many requests an account's list has. Open ones are
	// always in it.
	maxHistory = 500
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

// Ask stores a request that the helper of the agent's computer signed, and
// tells the owner. Asking the same again answers how it stands.
func (s *Service) Ask(ctx context.Context, a Agent, request, sig string) (Warned, error) {
	r, err := s.requestOf(a, request)
	if err != nil {
		return Warned{}, err
	}
	var out Warned
	var tell []string // the sign-ins to tell of a new request
	err = s.locked(ctx, a.Owner, a.MachineID, func(c *computer) (refused, err error) {
		if err := c.sessionLive(ctx, a); err != nil {
			return nil, err
		}
		if refused := c.mayAsk(r.Helper, request, sig); refused != nil {
			return refused, nil
		}
		// Before the time is looked at: whoever lost the answer may ask late.
		if old, err := c.KeyRequestOfHelper(ctx, r.ID); err == nil {
			if old.Body != request { // which names the account and the helper
				return kernel.Conflict("another request has this id").WithFix("ask again"), nil
			}
			out = Warned{State: string(old.State), Warned: old.Warned}
			return nil, nil
		} else if !kernel.Is(err, kernel.KindNotFound) {
			return nil, err
		}
		if !fresh(r.Asked, c.now) || !c.now.Before(time.Unix(r.Deadline, 0)) {
			return stale(), nil
		}
		q, refused, err := c.ask(ctx, a, r, request, sig)
		if q != nil {
			out, tell = Warned{State: string(q.State), Warned: q.Warned}, slices.Clone(c.helper.ApprovedBy)
		}
		return refused, err
	})
	if err != nil {
		return Warned{}, err
	}
	if s.push != nil && len(tell) > 0 {
		s.push.KeyRequested(ctx, a.Owner, r.ID, tell)
	}
	return out, nil
}

// requestOf reads an agent's request, which has to be about this server and
// the agent's own account and computer.
func (s *Service) requestOf(a Agent, request string) (keywire.Request, error) {
	r, err := keywire.ParseRequest([]byte(request))
	if err == nil && !kernel.HasPrefix(r.ID, "kr") {
		err = keywire.ErrMalformed
	}
	if err != nil {
		return r, unread(err)
	}
	if (keywire.Context{Server: r.Server, Account: r.Account, Machine: r.Machine}) != s.Context(a) {
		return r, elsewhere()
	}
	return r, nil
}

// mayAsk is nil when the owner allows the computer's helper and that helper
// signed the request.
func (c *computer) mayAsk(helper, request, sig string) error {
	if err := c.helper.MayAsk(); err != nil {
		return err
	}
	if helper != c.helper.ID {
		return badSignature()
	}
	return signedBy(c.helper.Key, keywire.PrefixRequest, request, sig)
}

// ask stores the new request, in place of the one the helper forgot. While
// the computer has to wait it stores none, but what it learned stays.
func (c *computer) ask(ctx context.Context, a Agent, r keywire.Request, body, sig string) (q *keydomain.Request, refused, err error) {
	for _, old := range c.open {
		old.Replace(c.helper, c.now)
	}
	c.helper.Warn(r.Admin)
	if err := c.save(ctx); err != nil {
		return nil, nil, err
	}
	if refused := c.helper.Waits(c.now); refused != nil {
		return nil, refused, nil
	}
	q = keydomain.NewRequest(c.helper, a.SessionID, r, body, sig)
	return q, nil, c.AddKeyRequest(ctx, q)
}

// Requests are the account's requests, the newest first.
func (s *Service) Requests(ctx context.Context, p Person) ([]RequestRow, error) {
	all, err := s.store.KeyRequests(ctx, p.Owner)
	if err != nil {
		return nil, err
	}
	var computers []string
	for _, q := range all {
		if q.Open() {
			computers = append(computers, q.MachineID)
		}
	}
	if len(computers) > 0 {
		slices.Sort(computers) // everybody takes the locks in one order
		err = s.store.InTx(ctx, func(r Repo) error {
			for _, id := range slices.Compact(computers) {
				if _, err := s.settled(ctx, r, p.Owner, id); err != nil {
					return err
				}
			}
			all, err = r.KeyRequests(ctx, p.Owner)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	out := make([]RequestRow, 0, min(len(all), maxHistory))
	for i, q := range all {
		if i < maxHistory || q.Open() {
			out = append(out, row(q, p))
		}
	}
	return out, nil
}

// Request is one request of the account.
func (s *Service) Request(ctx context.Context, p Person, id string) (out RequestRow, err error) {
	err = s.change(ctx, p.Owner, id, func(_ *computer, q *keydomain.Request) error {
		out = row(q, p)
		return nil
	})
	return out, err
}

func row(q *keydomain.Request, p Person) RequestRow {
	return RequestRow{ID: q.ID, Machine: q.MachineID, Warned: q.Warned, Request: q.Body, Sig: q.Sig, State: string(q.State), Result: q.Result,
		Uses: q.Uses, Status: q.Status, Mine: p.SignIn != "" && q.AnsweredBy == p.SignIn, LastReportMissing: q.LastReportMissing}
}

// Answer keeps the owner's sealed key until the helper fetches it.
func (s *Service) Answer(ctx context.Context, p Person, id string, in Answer) (state string, err error) {
	err = s.change(ctx, p.Owner, id, func(c *computer, q *keydomain.Request) error {
		err := q.Answer(c.helper, in.Sealed, in.SeenWarn, p.SignIn)
		state = string(q.State)
		return err
	})
	return state, err
}

// Refuse closes a request without a key.
func (s *Service) Refuse(ctx context.Context, owner kernel.OwnerID, id string) (state string, err error) {
	err = s.change(ctx, owner, id, func(c *computer, q *keydomain.Request) error {
		err := q.Refuse(c.helper, c.now)
		state = string(q.State)
		return err
	})
	return state, err
}

// Stop ends the use of a key. The helper hears it when it next checks.
func (s *Service) Stop(ctx context.Context, owner kernel.OwnerID, id string) (state string, err error) {
	err = s.change(ctx, owner, id, func(c *computer, q *keydomain.Request) error {
		err := q.Stop(c.helper, c.now)
		state = string(q.State)
		return err
	})
	return state, err
}

// Check tells the helper whether it may go on, and gives it the sealed key
// the first time after the owner sent it.
func (s *Service) Check(ctx context.Context, id, statement, sig string) (keywire.State, error) {
	return s.report(ctx, keywire.OpCheck, id, statement, sig, func(_ *computer, q *keydomain.Request, st keywire.Statement) (string, error) {
		return q.Check(st), nil
	})
}

// End closes a request for the helper.
func (s *Service) End(ctx context.Context, id, statement, sig string) (keywire.State, error) {
	return s.report(ctx, keywire.OpEnd, id, statement, sig, func(c *computer, q *keydomain.Request, st keywire.Statement) (string, error) {
		return "", q.End(c.helper, st, c.now)
	})
}

// CheckSigned is nil when the helper of request id signed the statement, for
// the call op. Check and End ask again themselves.
func (s *Service) CheckSigned(ctx context.Context, op, id, statement, sig string) error {
	_, _, err := s.statementOf(ctx, op, id, statement, sig)
	return err
}

// statementOf reads a helper's statement about request id, and the request.
// Of the request only what never changes may be used outside the lock.
func (s *Service) statementOf(ctx context.Context, op, id, statement, sig string) (keywire.Statement, *keydomain.Request, error) {
	fail := func(err error) (keywire.Statement, *keydomain.Request, error) { return keywire.Statement{}, nil, err }
	st, err := keywire.ParseStatement([]byte(statement))
	if err != nil {
		return fail(unread(err))
	}
	q, err := s.store.KeyRequestOfHelper(ctx, id)
	if err != nil {
		return fail(err)
	}
	if st.Op != op || st.ID != id || st.Helper != q.HelperID {
		return fail(badSignature())
	}
	if err := signedBy(q.Key, keywire.PrefixStatement, statement, sig); err != nil {
		return fail(err)
	}
	return st, q, nil
}

func (s *Service) report(ctx context.Context, op, id, statement, sig string,
	do func(c *computer, q *keydomain.Request, st keywire.Statement) (sealed string, refused error)) (keywire.State, error) {
	st, q, err := s.statementOf(ctx, op, id, statement, sig)
	if err != nil {
		return keywire.State{}, err
	}
	var out keywire.State
	err = s.change(ctx, q.Owner, id, func(c *computer, q *keydomain.Request) error {
		if !fresh(st.At, c.now) {
			return stale()
		}
		sealed, refused := do(c, q, st)
		out = keywire.State{State: string(q.State), Result: q.Result, Sealed: sealed}
		return refused
	})
	if err != nil {
		return keywire.State{}, err
	}
	return out, nil
}

// change runs do on a settled request of the account and stores what it did.
// do changes nothing of a request it refuses.
func (s *Service) change(ctx context.Context, owner kernel.OwnerID, id string, do func(c *computer, q *keydomain.Request) (refused error)) error {
	q, err := s.store.KeyRequest(ctx, owner, id)
	if err != nil {
		return err
	}
	return s.locked(ctx, owner, q.MachineID, func(c *computer) (refused, err error) {
		q, err := c.request(ctx, id)
		if err != nil {
			return nil, err
		}
		if refused := do(c, q); refused != nil {
			return refused, nil
		}
		return nil, c.save(ctx)
	})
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

// signedBy is signed for a key as it is stored.
func signedBy(key, prefix, body, sig string) error {
	pub, err := keywire.FromBase64(key)
	if err != nil {
		return kernel.Internal(err, "read a helper's stored key")
	}
	return signed(pub, prefix, body, sig)
}

func signed(pub ed25519.PublicKey, prefix, body, sig string) error {
	raw, err := keywire.FromBase64(sig)
	if err != nil || keywire.Verify(pub, prefix, keywire.Signed{Body: []byte(body), Sig: raw}) != nil {
		return badSignature()
	}
	return nil
}

func fresh(at int64, now time.Time) bool {
	return now.Sub(time.Unix(at, 0)).Abs() <= maxSkew
}

func badSignature() error {
	return kernel.Forbidden("this computer's helper didn't sign this").WithReason(kernel.ReasonBadSignature)
}

func stale() error {
	return kernel.Conflict("this message is too old, or the computer's clock is wrong").WithReason(kernel.ReasonStale).
		WithFix("set the computer's clock, then ask again")
}

func elsewhere() error {
	return kernel.Invalid("the helper is paired with another server, account or computer").WithFix("pair the helper with this server")
}

// unread is the refusal of a message keywire can't read.
func unread(err error) error {
	if errors.Is(err, keywire.ErrUpdate) {
		return kernel.Conflict("the helper's message is of a later version than this server reads").WithReason(kernel.ReasonNeedsUpdate).
			WithFix("update the server")
	}
	return kernel.Invalid("the helper's message is broken")
}
