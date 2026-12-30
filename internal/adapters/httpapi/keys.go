package httpapi

import (
	"net/http"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// KeyCalls answer the calls about keys for agents. Until they are given, every
// call is refused.
type KeyCalls struct {
	// Guard says which helper signed a call of AuthKeyHelper, or refuses it.
	// Every other call is let in or refused by its sign-in or session key, as
	// everywhere else, before anything here is asked.
	Guard func(r *http.Request, e spec.Endpoint) (*accessdomain.Principal, error)
	// Handle answers a call that was let in.
	Handle func(w http.ResponseWriter, r *http.Request, e spec.Endpoint, p *accessdomain.Principal) error
}

// MountKeys adds the calls about keys to a server that has them switched on,
// and names the feature. Call it before serving, once; without it the calls
// are unknown paths like any other. They pass the same checks as every other
// call: the client, the site it comes from, who asks, and the limits.
func (a *API) MountKeys(calls KeyCalls) {
	a.keys = true
	if calls.Guard != nil {
		a.keyHelper = func(r *http.Request, e spec.Endpoint) (*accessdomain.Principal, error) {
			r.Body = http.MaxBytesReader(nil, r.Body, maxKeyBody)
			return calls.Guard(r, e)
		}
	}
	for _, e := range spec.KeyEndpoints {
		a.mux.Handle(e.Method+" "+e.Path, a.wrap(e, func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			r.Body = http.MaxBytesReader(w, r.Body, maxKeyBody)
			if calls.Handle == nil {
				return noKeysYet()
			}
			return calls.Handle(w, r, e, p)
		}))
	}
}

func noKeysYet() error { return kernel.Unavailable("not built yet") }

// admit finds out who makes the call and whether they may. The helper of a
// request for a key has no sign-in: its own check decides, and without one
// nobody is the helper.
func (a *API) admit(r *http.Request, e spec.Endpoint) (*accessdomain.Principal, error) {
	if e.Auth == spec.AuthKeyHelper {
		if a.keyHelper == nil {
			return nil, noKeysYet()
		}
		return a.keyHelper(r, e)
	}
	p, err := a.authenticate(r, e.Auth)
	if err != nil {
		return nil, err
	}
	return p, checkEndpointGuard(e, p)
}

// features are what this server can do, by its own switches.
func (a *API) features() []string {
	out := spec.ServerFeatures()
	if a.keys {
		out = append(slices.Clip(out), spec.FeatureAgentKeys)
	}
	return out
}
