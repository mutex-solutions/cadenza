package keyuse

import (
	"context"
	"crypto/ed25519"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Check tells the computer how its request stands, and gives it the sealed
// key the first time after the owner sent it.
func (s *Service) Check(ctx context.Context, id, statement, sig string) (keywire.State, error) {
	return s.signedCall(ctx, keywire.OpCheck, id, statement, sig, func(c *computer, q *keydomain.Request, _ keywire.Statement, out *keywire.State) (refused, err error) {
		out.Sealed = q.Check(c.now)
		return nil, c.stopUsed(ctx, q)
	})
}

// stopUsed tells the one program of a key that was given once to end, as soon
// as its computer or session may ask no more. A key for a time ends when the
// request is settled.
func (c *computer) stopUsed(ctx context.Context, q *keydomain.Request) error {
	if q.Result != keywire.Consumed {
		return nil
	}
	live, err := c.SessionLiveSince(ctx, q.Owner, q.SessionID, time.Time{})
	may := live && c.helper != nil && c.helper.State == keydomain.HelperApproved && c.helper.Key == q.Key
	if err == nil && !may {
		q.StopUsed()
	}
	return err
}

// End closes a request for its computer.
func (s *Service) End(ctx context.Context, id, statement, sig string) (keywire.State, error) {
	return s.signedCall(ctx, keywire.OpEnd, id, statement, sig, func(c *computer, q *keydomain.Request, st keywire.Statement, _ *keywire.State) (refused, err error) {
		q.End(st.Reason, c.now)
		return nil, nil
	})
}

// Start allows one start, or doesn't. The start and the end of a key given
// once are stored before anybody hears yes, under the lock that Stop takes.
func (s *Service) Start(ctx context.Context, id, statement, sig string) (keywire.State, error) {
	return s.signedCall(ctx, keywire.OpStart, id, statement, sig, func(c *computer, q *keydomain.Request, st keywire.Statement, out *keywire.State) (refused, err error) {
		out.Attempt = st.Attempt
		if q.State != keydomain.RequestLive {
			return nil, nil // the state says why not
		}
		had, err := c.KeyStarts(ctx, q.Owner, q.ID)
		if err != nil {
			return nil, err
		}
		if refused := q.Start(st, had, c.now); refused != nil {
			return refused, nil
		}
		out.Authorized = true
		return nil, c.AddKeyRun(ctx, keydomain.NewRun(q, st, had, c.now))
	})
}

// Report takes what the computer says of a start, also long after its request
// was over. It never opens the request again, nor keeps it any longer.
func (s *Service) Report(ctx context.Context, id, statement, sig string) (keywire.State, error) {
	return s.signedCall(ctx, keywire.OpReport, id, statement, sig, func(c *computer, q *keydomain.Request, st keywire.Statement, out *keywire.State) (refused, err error) {
		out.Attempt = st.Attempt
		who, err := s.whose(ctx, c.Repo, q.Owner, q.MachineID)
		if err != nil {
			return nil, err
		}
		if who.removed || who.key != q.Key {
			return kernel.Conflict("this computer was removed").WithReason(kernel.ReasonNotPaired).WithFix("stop reporting"), nil
		}
		if (st.Method == keywire.Fill) != (q.Method == keywire.Fill) {
			return kernel.Invalid("this report is about another kind of request"), nil
		}
		if st.Submitted && q.Submit == "" {
			return kernel.Invalid("nobody asked for a button to be pressed"), nil
		}
		run, err := c.KeyRun(ctx, q.Owner, q.ID, st.Attempt)
		if err != nil {
			return nil, err
		}
		if beat, err := c.beyond(ctx, run, st); beat || err != nil {
			return nil, err
		}
		if !run.Report(st, c.now) {
			return nil, nil
		}
		return nil, c.SaveKeyReport(ctx, run)
	})
}

// beyond reports whether st only says that a start still runs which nobody
// lists: those are counted, and nothing more.
func (c *computer) beyond(ctx context.Context, r keydomain.Run, st keywire.Statement) (bool, error) {
	if st.Result != keywire.Running || !r.Launched || r.Attempt <= keydomain.MaxKept {
		return false, nil
	}
	listed, err := c.KeyRunListed(ctx, r)
	return !listed, err
}

// CheckSigned is nil when the computer of request id signed the statement,
// for the call op. The calls ask again themselves.
func (s *Service) CheckSigned(ctx context.Context, op, id, statement, sig string) error {
	_, _, err := s.statementOf(ctx, op, id, statement, sig)
	return err
}

// statementOf reads a computer's statement about request id, and the request.
// Of the request only what never changes may be used outside the lock.
func (s *Service) statementOf(ctx context.Context, op, id, statement, sig string) (keywire.Statement, *keydomain.Request, error) {
	fail := func(err error) (keywire.Statement, *keydomain.Request, error) { return keywire.Statement{}, nil, err }
	st, err := keywire.ParseStatement([]byte(statement))
	if err != nil {
		return fail(unread(err))
	}
	q, err := s.store.KeyRequestOfHelper(ctx, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return fail(badSignature()) // only who signed a request hears whether it is there
	}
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

// signedCall runs do for a statement that the request's computer signed just
// now, and answers how the request stands after it.
func (s *Service) signedCall(ctx context.Context, op, id, statement, sig string,
	do func(c *computer, q *keydomain.Request, st keywire.Statement, out *keywire.State) (refused, err error)) (keywire.State, error) {
	st, found, err := s.statementOf(ctx, op, id, statement, sig)
	if err != nil {
		return keywire.State{}, err
	}
	out := keywire.State{ID: id}
	err = s.change(ctx, found, nothingFirst, func(c *computer, q *keydomain.Request) (refused, err error) {
		if !fresh(st.At, c.now) {
			return stale(), nil
		}
		if refused, err := do(c, q, st, &out); refused != nil || err != nil {
			return refused, err
		}
		out.State, out.Result = string(q.State), q.Result
		if !q.GivenAt.IsZero() {
			out.Duration, out.Until, out.Remaining = q.Duration, unix(q.Until()), q.Remaining(c.now)
		}
		return nil, nil
	})
	if err != nil {
		return keywire.State{}, err
	}
	return out, nil
}

// signedBy is signed for a key as it is stored.
func signedBy(key, prefix, body, sig string) error {
	pub, err := keywire.FromBase64(key)
	if err != nil {
		return kernel.Internal(err, "read a computer's stored key")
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
	return kernel.Forbidden("this computer didn't sign this").WithReason(kernel.ReasonBadSignature)
}

func stale() error {
	return kernel.Conflict("this message is too old, or the clocks disagree").WithReason(kernel.ReasonStale).
		WithFix("set the computer's clock, then ask again")
}

func elsewhere() error {
	return kernel.Invalid("this computer's keys are paired with another server, account or computer").WithFix("pair the computer with this server")
}

// unread is the refusal of a message keywire can't read. It says nothing of
// what was in it.
func unread(err error) error {
	if errors.Is(err, keywire.ErrUpdate) {
		return kernel.Conflict("the message is of another version than this server reads").WithReason(kernel.ReasonNeedsUpdate).
			WithFix("update the older one: the server, or the CLI on this computer")
	}
	return kernel.Invalid("the message is broken")
}
