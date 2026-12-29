// Package relaypush sends notifications to the official iOS and Android apps
// through the Cadenza push relay. It implements notify.Sender for
// the "relay" provider. What it sends is the kind of notification, the
// artifact's id and the badge count, and the title and body unless the
// owner chose "No names" (protocol.go).
package relaypush

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// Provider is the provider name devices register with.
const Provider = "relay"

// DefaultURL is the relay the official apps use.
const DefaultURL = "https://push.mutex.solutions"

var _ notify.Sender = (*Sender)(nil)

// Config is the relay's address and this server's key.
type Config struct {
	URL string // e.g. DefaultURL; http only for local testing
	// Key signs every push; the relay knows the server by its public half.
	Key ed25519.PrivateKey
	// HTTPClient sends the requests. Nil means a client with a 15s timeout.
	HTTPClient *http.Client
	// Now is the clock for time stamps; nil means time.Now.
	Now func() time.Time
	// Wait pauses before the one retry after the relay said "too many";
	// nil means a timer that ends early with ctx. Tests replace it.
	Wait func(ctx context.Context, d time.Duration) error
}

// clockOff is how far two clocks differ at least when a refused push is sent
// again with the relay's time. The relay allows five minutes.
const clockOff = 4 * time.Minute

// retryAfter is how long Send waits before it asks a relay that answered
// "too many" once more. The relay's limits are approximate, so a push just
// over one often passes a moment later.
const retryAfter = 2 * time.Second

// Sender delivers notify.Messages through the relay.
type Sender struct {
	cfg  Config
	push string // the push URL
	// ahead is how far the relay's clock is ahead of this server's, once the
	// relay refused a push while they differed; the relay takes no push whose
	// time stamp is minutes off.
	ahead atomic.Int64
}

// New checks cfg and returns a Sender.
func New(cfg Config) (*Sender, error) {
	u, err := url.Parse(cfg.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, kernel.Invalid("push relay URL %q is not an http(s) URL", cfg.URL)
	}
	if len(cfg.Key) != ed25519.PrivateKeySize {
		return nil, kernel.Invalid("push relay needs an Ed25519 key")
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 15 * time.Second}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Wait == nil {
		cfg.Wait = wait
	}
	return &Sender{cfg: cfg, push: strings.TrimRight(cfg.URL, "/") + PathPush}, nil
}

// Provider returns "relay".
func (s *Sender) Provider() string { return Provider }

// ServerID is this server's id at the relay; the apps register for it.
func (s *Sender) ServerID() string { return ServerID(s.cfg.Key.Public().(ed25519.PublicKey)) }

// parseToken checks the app's registered relay token.
func parseToken(raw json.RawMessage) (Token, error) {
	var tok Token
	if err := json.Unmarshal(raw, &tok); err != nil || tok.Handle == "" || len(tok.Handle) > MaxHandleLength {
		return Token{}, kernel.Invalid(`relay token must be {"handle":"…"} from the push relay`)
	}
	return tok, nil
}

// ValidateToken rejects an over-long or malformed relay handle at device
// registration, before it is stored and every send would fail.
func (s *Sender) ValidateToken(token json.RawMessage) error {
	_, err := parseToken(token)
	return err
}

// Send signs and posts the push. msg's Kind, ThreadID and Badge leave the
// server; its title and body only when msg.Titled.
func (s *Sender) Send(ctx context.Context, token json.RawMessage, msg notify.Message) (notify.Result, error) {
	tok, err := parseToken(token)
	if err != nil {
		return notify.Result{}, err
	}
	p := Push{V: ProtocolVersion, Handle: tok.Handle, Kind: msg.Kind, ID: msg.ThreadID, Badge: min(msg.Badge, notify.MaxBadge),
		TS: s.now().Unix()}
	if msg.Titled {
		p.Title, p.Body = clip(msg.Title), clip(msg.Body)
	}
	body, err := encode(p)
	if err == nil && len(body) > MaxBodyBytes {
		// Text that escapes past the limit goes without: the relay's wording shows.
		p.Title, p.Body = "", ""
		body, err = encode(p)
	}
	if err != nil {
		return notify.Result{}, kernel.Internal(err, "encode push")
	}
	res, a, err := s.post(ctx, body)
	if a.status == http.StatusBadRequest && s.learnClock(a.date) {
		p.TS = s.now().Unix()
		if body, err = encode(p); err != nil {
			return notify.Result{}, kernel.Internal(err, "encode push")
		}
		res, a, err = s.post(ctx, body)
	}
	if a.status == http.StatusTooManyRequests && s.cfg.Wait(ctx, retryAfter) == nil {
		res, _, err = s.post(ctx, body)
	}
	return res, err
}

// now is the relay's time, as far as this server knows it.
func (s *Sender) now() time.Time { return s.cfg.Now().Add(time.Duration(s.ahead.Load())) }

// learnClock keeps the relay's time, date, and reports whether the push just
// refused had a time stamp far from it.
func (s *Sender) learnClock(date time.Time) bool {
	if date.IsZero() || date.Sub(s.now()).Abs() < clockOff {
		return false
	}
	s.ahead.Store(int64(date.Sub(s.cfg.Now())))
	return true
}

// answer is what the relay answered besides the result: its status, 0 for no
// answer, and its time, zero when it said none.
type answer struct {
	status int
	date   time.Time
}

// post signs body and sends it once.
func (s *Sender) post(ctx context.Context, body []byte) (notify.Result, answer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.push, bytes.NewReader(body))
	if err != nil {
		return notify.Result{}, answer{}, kernel.Internal(err, "build push request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(HeaderKey, base64.RawURLEncoding.EncodeToString(s.cfg.Key.Public().(ed25519.PublicKey)))
	req.Header.Set(HeaderSignature, base64.RawURLEncoding.EncodeToString(ed25519.Sign(s.cfg.Key, body)))
	return s.do(req)
}

// wait pauses for d, or ends early with ctx's error.
func wait(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// encode writes p as compact JSON, leaving <, > and & as they are.
func encode(p Push) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(p); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// clip keeps t to MaxTextBytes, cut at a whole character.
func clip(t string) string {
	if len(t) <= MaxTextBytes {
		return t
	}
	t = t[:MaxTextBytes-len("…")]
	for !utf8.ValidString(t) {
		t = t[:len(t)-1]
	}
	return t + "…"
}

// do sends the request and reads the relay's answer.
func (s *Sender) do(req *http.Request) (notify.Result, answer, error) {
	resp, err := s.cfg.HTTPClient.Do(req)
	if err != nil {
		e := kernel.Unavailable("push relay unreachable")
		e.Err = err
		return notify.Result{}, answer{}, e
	}
	defer resp.Body.Close()
	date, _ := http.ParseTime(resp.Header.Get("Date"))
	a := answer{resp.StatusCode, date}
	said, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	switch {
	case resp.StatusCode == http.StatusGone:
		return notify.Result{Gone: true}, a, nil
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return notify.Result{}, a, nil
	}
	e := kernel.Unavailable("push relay answered %d", resp.StatusCode)
	e.Err = fmt.Errorf("%s", strings.TrimSpace(string(said)))
	return notify.Result{}, a, e
}
