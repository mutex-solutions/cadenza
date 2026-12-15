package webpush

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	wp "github.com/SherClockHolmes/webpush-go"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/safedial"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// Provider names devices register with.
const (
	Provider            = "webpush"
	ProviderUnifiedPush = "unifiedpush"
)

// DefaultTTL is how long a push service keeps an undelivered message.
const DefaultTTL = 24 * time.Hour

var _ notify.Sender = (*Sender)(nil)

// Config holds the server's VAPID identity.
type Config struct {
	// VAPIDPublicKey and VAPIDPrivateKey are base64url keys, as made by
	// GenerateVAPIDKeys. The public key is also given to browsers.
	VAPIDPublicKey  string
	VAPIDPrivateKey string
	// Subscriber is a contact for push services: "mailto:you@example.com"
	// or an https URL. A bare e-mail address is also accepted.
	Subscriber string
	// TTL is how long push services keep a message for an offline browser.
	// Zero means DefaultTTL.
	TTL time.Duration
	// HTTPClient sends the requests. Nil means a client that dials only
	// public addresses and follows no redirects; tests pass their own.
	HTTPClient *http.Client
	// Provider is the name devices register with: Provider (the default)
	// or ProviderUnifiedPush.
	Provider string
	// Services are the push services a "webpush" endpoint's host must be
	// (or be under); nil means DefaultServices. UnifiedPush distributors are
	// self-hosted anywhere, so "unifiedpush" endpoints are not checked
	// against it: they only have to be on the public internet.
	Services []string
}

// Sender delivers notify.Messages to browser push subscriptions.
type Sender struct {
	cfg Config
}

// New checks cfg and returns a Sender.
func New(cfg Config) (*Sender, error) {
	if cfg.VAPIDPublicKey == "" || cfg.VAPIDPrivateKey == "" {
		return nil, kernel.Invalid("web push needs VAPID keys").WithFix("generate them with webpush.GenerateVAPIDKeys")
	}
	if cfg.Subscriber == "" {
		return nil, kernel.Invalid("web push needs a subscriber contact").WithFix("set it to mailto:you@example.com")
	}
	if cfg.TTL <= 0 {
		cfg.TTL = DefaultTTL
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = safedial.Client(safedial.Options{})
	}
	if cfg.Provider == "" {
		cfg.Provider = Provider
	}
	if cfg.Services == nil {
		cfg.Services = DefaultServices
	}
	return &Sender{cfg: cfg}, nil
}

// GenerateVAPIDKeys returns a new base64url VAPID key pair. The server makes
// one on first start and keeps it; changing it breaks every subscription.
func GenerateVAPIDKeys() (publicKey, privateKey string, err error) {
	privateKey, publicKey, err = wp.GenerateVAPIDKeys()
	if err != nil {
		return "", "", kernel.Internal(err, "could not generate VAPID keys")
	}
	return publicKey, privateKey, nil
}

// Provider returns "webpush" or "unifiedpush".
func (s *Sender) Provider() string { return s.cfg.Provider }

// Send encrypts msg as JSON and posts it to the subscription's endpoint.
// token is the browser's PushSubscription JSON:
// {"endpoint": "...", "keys": {"p256dh": "...", "auth": "..."}}.
// A 404 or 410 from the push service means the subscription is gone.
func (s *Sender) Send(ctx context.Context, token json.RawMessage, msg notify.Message) (notify.Result, error) {
	sub, err := s.parseToken(token)
	if err != nil {
		return notify.Result{}, err
	}
	payload, err := json.Marshal(msg)
	if err != nil {
		return notify.Result{}, kernel.Internal(err, "could not encode push message")
	}
	resp, err := wp.SendNotificationWithContext(ctx, payload, sub, &wp.Options{
		HTTPClient:      s.cfg.HTTPClient,
		Subscriber:      strings.TrimPrefix(s.cfg.Subscriber, "mailto:"),
		TTL:             int(s.cfg.TTL / time.Second),
		Urgency:         wp.UrgencyHigh,
		VAPIDPublicKey:  s.cfg.VAPIDPublicKey,
		VAPIDPrivateKey: s.cfg.VAPIDPrivateKey,
	})
	if err != nil {
		e := kernel.Unavailable("web push send failed")
		e.Err = err
		return notify.Result{}, e
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return notify.Result{Gone: true}, nil
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return notify.Result{ProviderID: resp.Header.Get("Location")}, nil
	default:
		e := kernel.Unavailable("web push service answered %d", resp.StatusCode)
		e.Err = fmt.Errorf("%s", strings.TrimSpace(string(body)))
		return notify.Result{}, e
	}
}

// parseToken decodes and checks a PushSubscription. The endpoint must be
// https so the server only posts to real push services over TLS, and for
// "webpush" one of the known browser push services.
func (s *Sender) parseToken(token json.RawMessage) (*wp.Subscription, error) {
	var sub wp.Subscription
	if err := json.Unmarshal(token, &sub); err != nil {
		return nil, kernel.Invalid("web push token is not a PushSubscription JSON object").
			WithFix(`send {"endpoint":"https://...","keys":{"p256dh":"...","auth":"..."}}`)
	}
	u, err := url.Parse(sub.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, kernel.Invalid("web push endpoint %q is not an https URL", sub.Endpoint)
	}
	if s.cfg.Provider == Provider && !knownService(u.Hostname(), s.cfg.Services) {
		return nil, kernel.Invalid("web push endpoint host %q is not a known push service", u.Hostname()).
			WithFix("subscribe from a browser, or add the service's host to CADENZA_WEBPUSH_SERVICES")
	}
	if sub.Keys.P256dh == "" || sub.Keys.Auth == "" {
		return nil, kernel.Invalid("web push token is missing keys.p256dh or keys.auth")
	}
	return &sub, nil
}
