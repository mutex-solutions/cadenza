package infrastructure

import (
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/propagation"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/hostclient"
	"github.com/mutex-solutions/cadenza/internal/pkg/safedial"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// NewHostClient is how this server reaches share hosts (sharing.Remote):
// only public addresses, since anyone signed in can name a host, unless
// trials allow this computer's own.
func NewHostClient(s Settings) sharing.Remote {
	hc := safedial.Client(safedial.Options{Timeout: hostclient.FileTimeout, AllowLoopback: s.ShareHostsLoopback})
	c := hostclient.New(hc, s.Version)
	if s.S3.Bucket == "" && s.PublicURL != "" {
		c.Own = &http.Client{Transport: ownBlobs(s.PublicURL)}
	}
	return c
}

// Inject on a clone at the last hop. net/http copies the original headers on
// redirect, so even a redirect to another host cannot carry traceparent.
type ownBlobs string

func (origin ownBlobs) RoundTrip(r *http.Request) (*http.Response, error) {
	ctx := r.Context()
	u := r.URL
	if tracework.Enabled(r.Context()) && u.User == nil && u.Scheme+"://"+u.Host == string(origin) && strings.HasPrefix(u.Path, diskblob.PathPrefix) {
		r = r.Clone(ctx)
		propagation.TraceContext{}.Inject(ctx, propagation.HeaderCarrier(r.Header))
	}
	return http.DefaultTransport.RoundTrip(r)
}
