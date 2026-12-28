package relaytest

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/relaypush"
)

// Delivery is what the relay forwarded to Apple or Google.
type Delivery struct {
	Platform, Token, Server, Kind, ID string
	Badge                             int
	Title, Text                       string // empty when the owner shows nothing personal
	Body                              []byte // the push body as the server sent it
}

// Relay is the stand-in. Its zero value is not usable; call New.
type Relay struct {
	key []byte
	now func() time.Time

	mu        sync.Mutex
	delivered []Delivery
	gone      map[string]bool
}

// New returns a relay that seals handles with key (32 bytes).
func New(key []byte, now func() time.Time) *Relay {
	return &Relay{key: key, now: now, gone: map[string]bool{}}
}

// Delivered lists the pushes forwarded so far.
func (r *Relay) Delivered() []Delivery {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.delivered)
}

// Unregister makes pushes to a native token answer 410 Gone.
func (r *Relay) Unregister(token string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gone[token] = true
}

// ServeHTTP answers POST /v1/handles and POST /v1/push.
func (r *Relay) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	switch {
	case req.Method == http.MethodPost && req.URL.Path == relaypush.PathHandles:
		r.handles(w, req)
	case req.Method == http.MethodPost && req.URL.Path == relaypush.PathPush:
		r.push(w, req)
	default:
		http.NotFound(w, req)
	}
}

func (r *Relay) handles(w http.ResponseWriter, req *http.Request) {
	var in struct{ Platform, Token, Server string }
	if json.NewDecoder(req.Body).Decode(&in) != nil || (in.Platform != "fcm" && in.Platform != "apns") ||
		in.Token == "" || len(in.Token) > relaypush.MaxTokenLength || in.Server == "" {
		http.Error(w, "bad handle request", http.StatusBadRequest)
		return
	}
	now := r.now().Unix()
	h, err := Seal(r.key, Sealed{Platform: in.Platform, Token: in.Token, Server: in.Server, Iat: now, Exp: now + relaypush.HandleTTLSeconds})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if len(h) > relaypush.MaxHandleLength {
		http.Error(w, "token is too long", http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]string{"handle": h})
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{0,64}$`)

func (r *Relay) push(w http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(io.LimitReader(req.Body, relaypush.MaxBodyBytes+1))
	if err != nil || len(body) > relaypush.MaxBodyBytes {
		http.Error(w, "push too large", http.StatusRequestEntityTooLarge)
		return
	}
	server, ok := verify(req.Header, body)
	if !ok {
		http.Error(w, "bad signature", http.StatusUnauthorized)
		return
	}
	p, ok := r.parse(body)
	if !ok {
		http.Error(w, "bad push: only v, handle, kind, id, badge and ts are allowed", http.StatusBadRequest)
		return
	}
	sealed, err := Open(r.key, p.Handle)
	if err != nil || sealed.Server != server {
		http.Error(w, "handle not made for this server", http.StatusForbidden)
		return
	}
	exp := sealed.Exp
	if sealed.Iat == 0 && sealed.Exp == 0 {
		exp = LegacyHandleIssuedAt + relaypush.HandleTTLSeconds
	}
	if exp <= r.now().Unix() {
		http.Error(w, "handle expired", http.StatusGone)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gone[sealed.Token] {
		http.Error(w, "token unregistered", http.StatusGone)
		return
	}
	r.delivered = append(r.delivered, Delivery{Platform: sealed.Platform, Token: sealed.Token, Server: server, Kind: p.Kind, ID: p.ID,
		Badge: p.Badge, Title: p.Title, Text: p.Body, Body: body})
	w.WriteHeader(http.StatusAccepted)
}

// verify checks the signature and returns the signer's server id.
func verify(h http.Header, body []byte) (string, bool) {
	pub, err1 := base64.RawURLEncoding.DecodeString(h.Get(relaypush.HeaderKey))
	sig, err2 := base64.RawURLEncoding.DecodeString(h.Get(relaypush.HeaderSignature))
	if err1 != nil || err2 != nil || len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, body, sig) {
		return "", false
	}
	return relaypush.ServerID(pub), true
}

// parse accepts exactly the protocol's fields with valid values.
func (r *Relay) parse(body []byte) (relaypush.Push, bool) {
	var p relaypush.Push
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(&p) != nil || p.V != relaypush.ProtocolVersion || len(p.Handle) > relaypush.MaxHandleLength ||
		!slices.Contains(notifydomain.Kinds, p.Kind) || !idPattern.MatchString(p.ID) || p.Badge < 0 || p.Badge > 99999 {
		return p, false
	}
	if (p.Title == "") != (p.Body == "") || len(p.Title) > relaypush.MaxTextBytes || len(p.Body) > relaypush.MaxTextBytes {
		return p, false
	}
	skew := r.now().Unix() - p.TS
	return p, skew <= relaypush.MaxSkewSeconds && skew >= -relaypush.MaxSkewSeconds
}
