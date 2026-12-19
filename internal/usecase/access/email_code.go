package access

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Emailed codes: a sign-in or setup email carries a 6-digit code and, for a
// browser, a link to the same attempt. The code works on any device, but
// only with the attempt id the requesting client was given, so the code
// alone is useless. Using the code or the link ends the attempt for both.
const (
	// CodeSignin is signing in (or an invite's sign-up) by email.
	CodeSignin = "signin"
	// CodeOwnerSetup is first-run setup on a server set up by email.
	CodeOwnerSetup = "owner-setup"
	// EmailCodeTries is how many codes may be checked against one attempt,
	// the right one included; then a new email is needed.
	EmailCodeTries = 5
	// emailCodeResend is how long a client waits before offering Resend.
	emailCodeResend = 30 * time.Second
	// wrongEmailCodesPerAddress caps wrong codes for one address across its
	// attempts in an attempt window.
	wrongEmailCodesPerAddress = 10
)

// emailAttempt is one request for an emailed code, before it is stored.
type emailAttempt struct {
	purpose string
	email   string
	account kernel.OwnerID
	// binding is the browser that asked; empty for an app.
	binding string
	data    any
	// deliver is false for an address that gets no email (no account, or not
	// the configured owner): the attempt is stored and answered the same
	// way, so the answer does not say which addresses exist.
	deliver bool
}

// issuedCode is what an attempt's email carries.
type issuedCode struct {
	sent EmailCodeSent
	code string
	link string // the link's token
}

// newEmailCode is a uniformly random 6-digit code from the CSPRNG.
func newEmailCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic("access: crypto/rand failed: " + err.Error())
	}
	return fmt.Sprintf("%06d", n.Int64())
}

// emailCodeHash is the stored form of a code: an HMAC keyed by the attempt
// id, which only the requesting client holds (the store keeps its hash). A
// copy of the table can't be searched for the codes without the ids.
func emailCodeHash(attempt, purpose, code string) string {
	m := hmac.New(sha256.New, []byte(attempt))
	m.Write([]byte(purpose + "\x00" + code))
	return hex.EncodeToString(m.Sum(nil))
}

// normalizeEmailCode keeps the digits of a typed or pasted code; "" unless
// there are exactly six.
func normalizeEmailCode(code string) string {
	var b strings.Builder
	for _, r := range code {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '\t':
		default:
			return ""
		}
	}
	if b.Len() != 6 {
		return ""
	}
	return b.String()
}

// issueEmailCode stores a new attempt, ending the address's older ones for
// this purpose, and logs it to the account's security log.
func (s *Signin) issueEmailCode(ctx context.Context, c Client, a emailAttempt) (issuedCode, error) {
	raw, err := json.Marshal(a.data)
	if err != nil {
		return issuedCode{}, kernel.Internal(err, "encode email code")
	}
	now := s.d.Clock.Now()
	out := issuedCode{code: newEmailCode(), link: kernel.NewSecret(""),
		sent: EmailCodeSent{Attempt: kernel.NewSecret(""), Expires: kernel.Millis(now.Add(EmailLinkTTL)), ResendIn: int(emailCodeResend / time.Second)}}
	row := &EmailCode{AttemptHash: kernel.HashSecret(out.sent.Attempt), LinkHash: kernel.HashSecret(out.link), Purpose: a.purpose,
		Email: a.email, Account: a.account, CodeHash: emailCodeHash(out.sent.Attempt, a.purpose, out.code),
		BindingHash: bindingHash(a.binding), Data: raw, CreatedAt: now, ExpiresAt: now.Add(EmailLinkTTL)}
	err = s.d.Store.InTx(ctx, func(r Repo) error {
		if err := r.RetireEmailCodes(ctx, a.email, a.purpose, now); err != nil {
			return err
		}
		if err := r.CreateEmailCode(ctx, row); err != nil {
			return err
		}
		if !a.deliver || a.account == "" {
			return nil
		}
		return s.logClient(ctx, r, a.account, LogEmailCodeSent, c, a.purpose)
	})
	return out, err
}

// checkEmailCode uses up an attempt with its code: the attempt must be live,
// of this purpose, and started by this kind of client (a browser with its
// cookie, or an app). Every check is counted in the store before it is
// made, so no more than EmailCodeTries codes are ever checked against one
// attempt, however many arrive at once; the right code then ends it once.
func (s *Signin) checkEmailCode(ctx context.Context, c Client, purpose, attempt, code string, app bool) (*EmailCode, error) {
	n := normalizeEmailCode(code)
	if n == "" || attempt == "" {
		return nil, kernel.Invalid("enter the 6-digit code from the email").WithFix("type or paste the code exactly as the email shows it")
	}
	h := kernel.HashSecret(attempt)
	now := s.d.Clock.Now()
	var row *EmailCode
	var right, slowed, lost, mismatch bool
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		var err error
		if row, err = r.TryEmailCode(ctx, h, purpose, now, EmailCodeTries); err != nil {
			return err
		}
		if slowed = s.tries.over(emailGuessKey(row.Email), wrongEmailCodesPerAddress); slowed {
			return nil
		}
		if mismatch = codeClientMismatch(row, c, app) != nil; mismatch {
			return nil
		}
		if !kernel.SecretEqual(row.CodeHash, emailCodeHash(attempt, purpose, n)) {
			return nil
		}
		used, err := r.UseEmailCode(ctx, h, now)
		right, lost = used, !used
		return err
	})
	if kernel.Is(err, kernel.KindNotFound) || lost {
		return nil, errEmailCodeEnded()
	}
	if err != nil {
		return nil, err
	}
	if right {
		return row, nil
	}
	if !slowed {
		s.tries.add(emailGuessKey(row.Email))
	}
	if err := s.codeFailed(ctx, row, c); err != nil {
		return nil, err
	}
	switch {
	case slowed:
		return nil, errSlowDown()
	case mismatch:
		return nil, codeClientMismatch(row, c, app)
	}
	return nil, errWrongEmailCode(EmailCodeTries - row.Tries)
}

// codeClientMismatch refuses a code finished by another kind of client than
// the one that asked: a browser's attempt only in that browser, an app's
// only through the app's token exchange.
func codeClientMismatch(row *EmailCode, c Client, app bool) error {
	if app != (row.BindingHash == "") {
		return kernel.Unauthorized("this code was asked for somewhere else").WithFix("enter it where you asked for it, or ask for a new code")
	}
	if !app && !kernel.SecretEqual(row.BindingHash, bindingHash(c.Binding)) {
		return kernel.Unauthorized("this code was asked for in another browser").WithFix("enter it in the browser where you asked for it, or ask for a new code")
	}
	return nil
}

// codeFailed writes a wrong code, and the attempt's lockout, to the
// account's security log, when the address has an account. The code itself
// is never logged.
func (s *Signin) codeFailed(ctx context.Context, row *EmailCode, c Client) error {
	if row.Account == "" {
		return nil
	}
	return s.d.Store.InTx(ctx, func(r Repo) error {
		if err := s.logClient(ctx, r, row.Account, LogSigninFailed, c, ""); err != nil {
			return err
		}
		if row.Tries < EmailCodeTries {
			return nil
		}
		return s.logClient(ctx, r, row.Account, LogEmailCodeLocked, c, row.Purpose)
	})
}

// takeEmailLink uses up an attempt with its link, in the browser that asked.
// Like the code, it works once, and not after the attempt was locked.
func (s *Signin) takeEmailLink(ctx context.Context, c Client, purpose, token string) (*EmailCode, error) {
	row, err := s.d.Store.TakeEmailLink(ctx, kernel.HashSecret(token), purpose, s.d.Clock.Now(), EmailCodeTries)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.Unauthorized("this link was already used, replaced by a newer email, or expired").
			WithFix("ask for a new email")
	}
	if err != nil {
		return nil, err
	}
	if row.BindingHash == "" || !kernel.SecretEqual(row.BindingHash, bindingHash(c.Binding)) {
		return nil, kernel.Unauthorized("this link was asked for in another browser").
			WithFix("open the link in the browser where you asked for it, or enter the code there")
	}
	return row, nil
}

// logClient writes one line of an account's security log about a client
// that has no device yet.
func (s *Signin) logClient(ctx context.Context, r Repo, account kernel.OwnerID, kind string, c Client, detail string) error {
	return r.AppendSecurity(ctx, &SecurityEntry{ID: kernel.NewID("sl"), Account: account, At: s.d.Clock.Now(), Kind: kind,
		Method: MethodEmail, Device: accessdomain.DeviceName(c.UserAgent), Where: c.IP, Detail: detail})
}

// emailGuessKey counts one address's wrong codes across its attempts.
func emailGuessKey(email string) string { return "emailcode:" + email }

func errEmailCodeEnded() error {
	return kernel.Unauthorized("this code no longer works: it was used, replaced by a newer email, expired or tried too often").
		WithFix("ask for a new code")
}

func errWrongEmailCode(left int) error {
	if left <= 0 {
		return kernel.Unauthorized("wrong code, tried too often").WithFix("ask for a new code")
	}
	return kernel.Unauthorized("wrong code").WithFix("check the code in the newest email; %d more tries", left)
}
