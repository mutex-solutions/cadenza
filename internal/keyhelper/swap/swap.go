// Package swap puts the person's key in place of the pass a program shows, and
// makes sure the service's reply doesn't carry the key back to the program.
package swap

import (
	"bytes"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

// Why a request or a reply is refused, besides keyhelper.ErrPass and ErrEcho.
// None says what was in it.
var (
	errNoKey   = errors.New("there is no key")
	errRequest = errors.New("the request is one the service must not get")
	errService = errors.New("the service has no address to send to")
	errName    = errors.New("the name of a header has a space in it")
	errEncoded = errors.New("the reply is encoded, so it can't be searched for the key")
)

const bearer = "Bearer "

// passedOn are the headers of the program the service gets, besides npm's own.
var passedOn = []string{"Accept", "User-Agent", "If-None-Match", "If-Modified-Since"}

const npmHeaders = "Npm-"

type swapper struct{}

// New is the swapper of the key helper.
func New() keyhelper.Swapper { return swapper{} }

// Outgoing makes a new request for the service of the grant, with the key and
// only what may be passed on. ErrPass is for the pass alone and comes first;
// a request refused for anything else showed the right one.
func (swapper) Outgoing(r *http.Request, g *keyhelper.Grant) (*http.Request, error) {
	if !showsPass(r.Header, g.Pass) {
		return nil, keyhelper.ErrPass
	}
	key := keyOf(g)
	if len(key) == 0 {
		return nil, errNoKey
	}
	if spaced(r.Header) {
		return nil, errName
	}
	if !slices.Contains(g.Profile.Methods, r.Method) || r.ContentLength != 0 || // -1 for a body in chunks
		repeatsPass(r.Header, g.Pass) {
		return nil, errRequest
	}
	target, err := address(r.URL, g)
	if err != nil {
		return nil, err
	}
	out, err := http.NewRequestWithContext(r.Context(), r.Method, g.Profile.Address, nil)
	if err != nil {
		return nil, errService // its own text would repeat the address
	}
	out.URL, out.Host = target, strings.TrimSuffix(target.Host, ":443")
	out.Header["User-Agent"] = nil // else Go names itself
	for name, values := range r.Header {
		if (slices.Contains(passedOn, name) || strings.HasPrefix(name, npmHeaders)) && !named(r.Header["Connection"], name) {
			out.Header[name] = slices.Clone(values)
		}
	}
	out.Header.Set("Accept-Encoding", "identity") // an encoded reply can't be searched
	out.Header.Set("Authorization", bearer+string(key))
	return out, nil
}

// Incoming searches the head of the reply for the key, takes out what the
// program must not get, and has the body searched while it is read. A refused
// reply gets such a body too: reading it gives the refusal, and closing it
// repeats nothing of the service.
func (swapper) Incoming(resp *http.Response, g *keyhelper.Grant) error {
	key := keyOf(g)
	refused := checkHead(resp, key)
	resp.Header.Del("Set-Cookie")
	resp.Header.Del("Location")
	resp.Status, resp.Trailer = "", nil
	resp.Body = &searched{resp: resp, body: resp.Body, grant: g, size: len(key), buf: make([]byte, len(key)+bufferSize), err: refused}
	return refused
}

// checkHead says why the program must not get the reply. The key comes first.
func checkHead(resp *http.Response, key []byte) error {
	if len(key) == 0 {
		return errNoKey
	}
	if bytes.Contains([]byte(resp.Status), key) || holds(resp.Header, key) {
		return keyhelper.ErrEcho
	}
	if spaced(resp.Header) {
		return errName
	}
	for _, encoding := range resp.Header["Content-Encoding"] {
		if !strings.EqualFold(encoding, "identity") {
			return errEncoded
		}
	}
	return nil
}

// keyOf is the key as the service gets it: a header loses the spaces around
// its value, so a reply would repeat the key without them. Empty once the key
// is wiped, also when that leaves zeros. It is no copy.
func keyOf(g *keyhelper.Grant) []byte { return bytes.Trim(g.Key.Bytes(), " \x00") }

// showsPass: the right pass stands in Authorization, once.
func showsPass(h http.Header, pass string) bool {
	shown := h["Authorization"]
	return pass != "" && len(shown) == 1 && subtle.ConstantTimeCompare([]byte(shown[0]), []byte(bearer+pass)) == 1
}

// repeatsPass: the pass also stands in another header.
func repeatsPass(h http.Header, pass string) bool {
	rest := h.Clone()
	delete(rest, "Authorization")
	return holds(rest, []byte(pass))
}

// address is where the request goes: always the service of the grant, with the
// program's path and query. An error when they have the pass in them.
func address(from *url.URL, g *keyhelper.Grant) (*url.URL, error) {
	service, err := url.Parse(g.Profile.Address)
	if err != nil || service.Scheme != "https" || service.Host == "" {
		return nil, errService
	}
	if from.Host != "" || !strings.HasPrefix(from.Path, "/") {
		return nil, errRequest
	}
	to := &url.URL{Scheme: service.Scheme, Host: service.Host, Path: from.Path, RawPath: from.RawPath, RawQuery: from.RawQuery}
	plain, err := url.PathUnescape(to.RequestURI())
	if err != nil || strings.Contains(plain, g.Pass) {
		return nil, errRequest
	}
	return to, nil
}

// spaced: a name has a space in it. Reading keeps "Location : x" under a name
// of its own, so it would pass for a header nobody knows.
func spaced(h http.Header) bool {
	for name := range h {
		if strings.Contains(name, " ") {
			return true
		}
	}
	return false
}

// named: a Connection header names it, so it is meant for the helper only.
func named(connection []string, name string) bool {
	for _, line := range connection {
		for one := range strings.SplitSeq(line, ",") {
			if strings.EqualFold(strings.TrimSpace(one), name) {
				return true
			}
		}
	}
	return false
}

// holds: secret stands in a value, or begins in a name, there in any case, for
// reading a header changes the case of its name.
func holds(h http.Header, secret []byte) bool {
	for name, values := range h {
		for _, value := range values {
			line := []byte(name + ": " + value)
			for i := 0; i < len(name) && i+len(secret) <= len(line); i++ {
				if bytes.EqualFold(line[i:i+len(secret)], secret) {
					return true
				}
			}
			if bytes.Contains([]byte(value), secret) {
				return true
			}
		}
	}
	return false
}
