package access

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Emailed codes: a sign-in or setup email carries a 6-digit code and, for a
// browser, a link to the same attempt. The code works on any device, but
// only with the attempt id the requesting client was given and from that
// client, so the code alone is useless. Using the code or the link ends the
// attempt for both.
const (
	// CodeSignin is signing in by email.
	CodeSignin = "signin"
	// CodeInvite is an invite's sign-up by email (a link only).
	CodeInvite = "invite"
	// CodeOwnerSetup is first-run setup on a server set up by email.
	CodeOwnerSetup = "owner-setup"
	// EmailCodeTries is how many codes may be checked against one attempt,
	// the right one included; then a new email is needed.
	EmailCodeTries = 5
	// emailCodeResend is how long a client waits before offering Resend.
	emailCodeResend = 30 * time.Second
	// emailsPerAddress and appEmailsPerAddress are how many emails one
	// address gets per attemptWindow; a request from the phone app, which
	// has no human check, gets a smaller allowance.
	emailsPerAddress    = 3
	appEmailsPerAddress = 2
	// MinAppKey is the shortest key a phone app may bind its attempt to.
	MinAppKey = 32
)

// emailAttempt is one request for an emailed code, before it is stored.
type emailAttempt struct {
	purpose string
	email   string
	account kernel.OwnerID
	// bindingHash is the client that asked (bindingHash, appBindingHash).
	bindingHash string
	// app is a request from the phone app: a smaller email allowance.
	app  bool
	data any
	// once is how long the same client asking for the same again gets no new
	// email (errEmailedAlready), so the one on its way keeps working; 0 for
	// every time a new one.
	once time.Duration
	// deliver is false for an address that gets no email (no account, or not
	// the configured owner): the attempt is stored, logged and answered the
	// same way, so neither the answer nor its cost says which addresses exist.
	deliver bool
	// still refuses what wouldn't be emailed if it were asked for now, as r
	// has it: asked again before each try.
	still func(ctx context.Context, r Repo) error
}

// errEmailedAlready is the same client asking again within emailAttempt.once.
var errEmailedAlready = errors.New("access: this was emailed a moment ago")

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

// appBindingHash is the stored form of a phone app's own key. It can never
// equal a browser cookie's (bindingHash), so an app's attempt finishes only
// in that app and a browser's only in that browser.
func appBindingHash(key string) string { return kernel.HashSecret("app\x00" + key) }

// checkAppKey refuses a key too short to bind an attempt to.
func checkAppKey(key string) error {
	if len(key) < MinAppKey {
		return kernel.Invalid("the app key must be at least %d characters", MinAppKey).WithFix("send a random key the app keeps for this sign-in")
	}
	return nil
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

// sendEmailCode issues an attempt and emails its code (and link) with
// mail(issued). A place in the outbox is taken first, so a full outbox
// refuses before anything changes; the email is then sent, or for nobody
// dropped, the same way.
func (s *Signin) sendEmailCode(ctx context.Context, c Client, a emailAttempt, mail func(issuedCode) Mail) (EmailCodeSent, error) {
	slot, err := s.out.reserve()
	if err != nil {
		return EmailCodeSent{}, err
	}
	is, err := s.issueEmailCode(ctx, c, a)
	if err != nil {
		slot.release()
		return EmailCodeSent{}, err
	}
	until := time.UnixMilli(is.sent.Expires)
	return is.sent, s.mail(ctx, slot, queuedMail{m: mail(is), deliver: a.deliver, until: until, attempt: kernel.HashSecret(is.sent.Attempt), still: a.still})
}

// issueEmailCode stores a new attempt in one transaction: it counts the
// email against the address's allowance, ends the same client's older
// attempt for this address and purpose (other clients' stay), and logs it.
// Two requests at once from one client can't both leave a live attempt: the
// store allows one per client, and the loser tries again.
func (s *Signin) issueEmailCode(ctx context.Context, c Client, a emailAttempt) (issuedCode, error) {
	raw, err := json.Marshal(a.data)
	if err != nil {
		return issuedCode{}, kernel.Internal(err, "encode email code")
	}
	limit := emailsPerAddress
	if a.app {
		limit = appEmailsPerAddress
	}
	for try := 0; ; try++ {
		now := s.d.Clock.Now()
		out := issuedCode{code: newEmailCode(), link: kernel.NewSecret(""),
			sent: EmailCodeSent{Attempt: kernel.NewSecret(""), Expires: kernel.Millis(now.Add(EmailLinkTTL)), ResendIn: int(emailCodeResend / time.Second)}}
		row := &EmailCode{AttemptHash: kernel.HashSecret(out.sent.Attempt), LinkHash: kernel.HashSecret(out.link), Purpose: a.purpose,
			Email: a.email, Account: a.account, CodeHash: emailCodeHash(out.sent.Attempt, a.purpose, out.code),
			BindingHash: a.bindingHash, Data: raw, CreatedAt: now, ExpiresAt: now.Add(EmailLinkTTL)}
		since := row.ExpiresAt // later than any attempt there is: each one ends
		if a.once > 0 {
			since = now.Add(-a.once)
		}
		// Attempt rows first, then the address's guard row: the order a code
		// check and a link take them in too, so Postgres can't deadlock them.
		err = s.d.Store.InTx(ctx, func(r Repo) error {
			if a.once > 0 {
				if asked, err := r.EmailCodeAsked(ctx, row, since); err != nil {
					return err
				} else if asked {
					return errEmailedAlready
				}
			}
			if err := r.RetireEmailCodes(ctx, row, since, now); err != nil {
				return err
			}
			if err := r.CreateEmailCode(ctx, row); err != nil {
				return err
			}
			n, since, err := r.CountEmailSent(ctx, a.email, a.purpose, now, now.Add(-attemptWindow))
			if err != nil {
				return err
			}
			if n > limit {
				// The address's window started at since: the count starts
				// afresh when it ends.
				return errSlowDown(max(since.Add(attemptWindow).Sub(now), time.Second))
			}
			return s.logClient(ctx, r, logAccount(a.deliver, a.account), LogEmailCodeSent, c, a.purpose)
		})
		if !kernel.Is(err, kernel.KindConflict) || try == 2 {
			return out, err
		}
	}
}

// logAccount is whose security log a line about an attempt goes to: the
// account's, or none (""), which costs the same and is never read.
func logAccount(deliver bool, account kernel.OwnerID) kernel.OwnerID {
	if !deliver {
		return ""
	}
	return account
}

// logClient writes one line of an account's security log about a client
// that has no device yet; account "" writes the same line for nobody.
func (s *Signin) logClient(ctx context.Context, r Repo, account kernel.OwnerID, kind string, c Client, detail string) error {
	return r.AppendSecurity(ctx, &SecurityEntry{ID: kernel.NewID("sl"), Account: account, At: s.d.Clock.Now(), Kind: kind,
		Method: MethodEmail, Device: accessdomain.DeviceName(c.UserAgent), Where: c.IP, Detail: detail})
}
