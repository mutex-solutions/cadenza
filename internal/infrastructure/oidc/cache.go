package oidc

import (
	"context"
	"net/http"
	"sync"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// providerCache keeps each issuer's discovered provider for a while. A
// provider holds its key set, so keys fetched once are reused until the TTL
// ends or a token names an unknown key.
type providerCache struct {
	client *http.Client
	ttl    time.Duration
	now    func() time.Time

	mu      sync.Mutex
	entries map[string]cachedProvider
}

type cachedProvider struct {
	p       *gooidc.Provider
	fetched time.Time
}

func newProviderCache(client *http.Client, ttl time.Duration, now func() time.Time) *providerCache {
	return &providerCache{client: client, ttl: ttl, now: now, entries: map[string]cachedProvider{}}
}

// get returns the issuer's provider, discovering it when missing or stale.
// A failed discovery is not kept, so the next sign-in tries again.
func (c *providerCache) get(ctx context.Context, issuer string) (*gooidc.Provider, error) {
	c.mu.Lock()
	e, ok := c.entries[issuer]
	c.mu.Unlock()
	if ok && c.now().Sub(e.fetched) < c.ttl {
		return e.p, nil
	}
	p, err := gooidc.NewProvider(gooidc.ClientContext(ctx, c.client), issuer)
	if err != nil {
		e := kernel.Unavailable("could not reach the SSO provider at %s", issuer).
			WithFix("check the issuer URL in Settings → Server admin → Sign-up and sign-in → Company SSO, and that the provider is up").
			WithReason(kernel.ReasonSSOAway)
		e.Err = err
		return nil, forLog(e)
	}
	c.mu.Lock()
	c.entries[issuer] = cachedProvider{p: p, fetched: c.now()}
	c.mu.Unlock()
	return p, nil
}
