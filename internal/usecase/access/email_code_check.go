package access

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Wrong codes per address and purpose, kept in the store: this many within
// emailFailureMemory lock the address's codes (not its links) for
// firstEmailLock, and every later lockout for laterEmailLock. A right code
// or link starts again.
const (
	emailFailuresBeforeLock = 10
	emailFailureMemory      = 24 * time.Hour
	// emailLockoutMemory is how long an address must stay quiet (no wrong
	// code, no lockout running) before its lockouts start from the first,
	// one-hour one again.
	emailLockoutMemory = 7 * 24 * time.Hour
	firstEmailLock     = time.Hour
	laterEmailLock     = 24 * time.Hour
)

// emailLockFor is how long the next lockout lasts after lockouts earlier ones.
func emailLockFor(lockouts int) time.Duration {
	if lockouts == 0 {
		return firstEmailLock
	}
	return laterEmailLock
}

// codeCheck is what one checked code came to.
type codeCheck struct {
	row      *EmailCode
	right    bool
	lost     bool      // the right code, but another request used the attempt first
	locked   time.Time // the address's codes are locked until then
	mismatch bool      // finished from another client than the one that asked
}

// checkEmailCode uses up an attempt with its code. The attempt must be live,
// of this purpose, and finished by the client that asked: the browser with
// its cookie, or the app with its key (appKey, "" for a browser). Every
// check is counted in the store before it is made, so no more than
// EmailCodeTries codes are ever checked against one attempt, however many
// arrive at once; a wrong code also counts against the address, whose codes
// lock after emailFailuresBeforeLock. The work is the same whether or not
// the address has an account.
func (s *Signin) checkEmailCode(ctx context.Context, c Client, purpose, attempt, code, appKey string) (*EmailCode, error) {
	n := normalizeEmailCode(code)
	if n == "" || attempt == "" {
		return nil, kernel.Invalid("enter the 6-digit code from the email").WithFix("type or paste the code exactly as the email shows it")
	}
	var res codeCheck
	err := s.retryBusy(ctx, func(r Repo) error {
		var err error
		res, err = s.tryEmailCode(ctx, r, c, codeTry{purpose: purpose, attempt: attempt, code: n, appKey: appKey})
		return err
	})
	switch {
	case kernel.Is(err, kernel.KindNotFound) || res.lost:
		return nil, errEmailCodeEnded()
	case err != nil:
		return nil, err
	case res.right:
		return res.row, nil
	case !res.locked.IsZero():
		return nil, errEmailCodesLocked(res.locked.Sub(s.d.Clock.Now()), appKey != "")
	case res.mismatch:
		return nil, kernel.Unauthorized("this code was asked for somewhere else").
			WithFix("enter it where you asked for it, or ask for a new code")
	}
	return nil, errWrongEmailCode(EmailCodeTries - res.row.Tries)
}

// codeTry is one code typed for an attempt, from a browser or (appKey) the app.
type codeTry struct {
	purpose, attempt, code, appKey string
}

// tryEmailCode is checkEmailCode's transaction.
func (s *Signin) tryEmailCode(ctx context.Context, r Repo, c Client, t codeTry) (codeCheck, error) {
	now := s.d.Clock.Now()
	h := kernel.HashSecret(t.attempt)
	purpose := t.purpose
	row, err := r.TryEmailCode(ctx, h, purpose, now, EmailCodeTries)
	if err != nil {
		return codeCheck{}, err
	}
	res := codeCheck{row: row}
	until, err := r.EmailCodeLockedUntil(ctx, row.Email, purpose)
	if err != nil || now.Before(until) {
		res.locked = until
		return res, err
	}
	want := bindingHash(c.Binding)
	if t.appKey != "" {
		want = appBindingHash(t.appKey)
	}
	if res.mismatch = !kernel.SecretEqual(row.BindingHash, want); res.mismatch {
		return res, nil
	}
	if kernel.SecretEqual(row.CodeHash, emailCodeHash(t.attempt, purpose, t.code)) {
		used, err := r.UseEmailCode(ctx, h, now)
		if err != nil || !used {
			res.lost = !used
			return res, err
		}
		res.right = true
		return res, r.ClearEmailCodeFailures(ctx, row.Email, purpose)
	}
	return res, s.wrongEmailCode(ctx, r, c, row, now, &res)
}

// wrongEmailCode counts a wrong code against the address, locks its codes
// after too many, and logs both (for nobody when it has no account). The
// code itself is never logged.
func (s *Signin) wrongEmailCode(ctx context.Context, r Repo, c Client, row *EmailCode, now time.Time, res *codeCheck) error {
	failures, lockouts, err := r.CountEmailCodeFailure(ctx, row.Email, row.Purpose, now, now.Add(-emailFailureMemory), now.Add(-emailLockoutMemory))
	if err != nil {
		return err
	}
	if err := s.logClient(ctx, r, row.Account, LogSigninFailed, c, ""); err != nil {
		return err
	}
	if failures < emailFailuresBeforeLock {
		if row.Tries < EmailCodeTries {
			return nil
		}
		return s.logClient(ctx, r, row.Account, LogEmailCodeLocked, c, "attempt")
	}
	res.locked = now.Add(emailLockFor(lockouts))
	if err := r.LockEmailCodes(ctx, row.Email, row.Purpose, res.locked); err != nil {
		return err
	}
	return s.logClient(ctx, r, row.Account, LogEmailCodeLocked, c, "address")
}

// takeEmailLink uses up an attempt with its link, in the browser that asked:
// opened anywhere else, the attempt and its code are left alone. Like the
// code, it works once and not after the attempt was tried too often; unlike
// the code, it works while the address's codes are locked.
func (s *Signin) takeEmailLink(ctx context.Context, c Client, purpose, token string) (*EmailCode, error) {
	var row *EmailCode
	err := s.retryBusy(ctx, func(r Repo) error {
		var err error
		row, err = r.TakeEmailLink(ctx, kernel.HashSecret(token), purpose, bindingHash(c.Binding), s.d.Clock.Now(), EmailCodeTries)
		if err != nil {
			return err
		}
		return r.ClearEmailCodeFailures(ctx, row.Email, purpose)
	})
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.Unauthorized("this link doesn't work here: it was already used, replaced by a newer email, expired, or asked for in another browser").
			WithFix("open it in the browser where you asked, or type the code there")
	}
	return row, err
}

// retryBusy runs an email-code transaction, again up to twice when the
// store reports a conflict: a deadlock or serialization failure the store
// rolled back (nothing in fn has side effects outside the transaction).
func (s *Signin) retryBusy(ctx context.Context, fn func(Repo) error) error {
	var err error
	for range 3 {
		if err = s.d.Store.InTx(ctx, fn); !kernel.Is(err, kernel.KindConflict) {
			return err
		}
	}
	return err
}

func errEmailCodeEnded() error {
	return kernel.Unauthorized("this code no longer works: it was used, replaced by a newer email, expired or tried too often").
		WithFix("ask for a new code")
}

func errWrongEmailCode(left int) error {
	if left <= 0 {
		return kernel.Unauthorized("that code isn't right, and it was tried too often").WithFix("ask for a new code")
	}
	if left == 1 {
		return kernel.Unauthorized("that code isn't right: 1 try left").WithFix("check the code in the newest email")
	}
	return kernel.Unauthorized("that code isn't right: %d tries left", left).WithFix("check the code in the newest email")
}

// errEmailCodesLocked is the rate-limit answer while an address's codes are
// locked, with the way in that still works.
func errEmailCodesLocked(after time.Duration, app bool) error {
	e := kernel.RateLimited(after)
	if app {
		// The app's emails have no link: the browser's sign-in has one.
		return e.WithFix("%s, or go back and use Continue to sign in in the browser, where the emailed link still works", e.Fix)
	}
	return e.WithFix("%s, or open the link in the email, in the browser where you asked; it still works", e.Fix)
}
