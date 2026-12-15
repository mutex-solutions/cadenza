package infrastructure

import (
	"github.com/mutex-solutions/cadenza/internal/infrastructure/hostclient"
	"github.com/mutex-solutions/cadenza/internal/pkg/safedial"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// NewHostClient is how this server reaches share hosts (sharing.Remote):
// only public addresses, since anyone signed in can name a host, unless
// trials allow this computer's own.
func NewHostClient(s Settings) sharing.Remote {
	hc := safedial.Client(safedial.Options{Timeout: hostclient.FileTimeout, AllowLoopback: s.ShareHostsLoopback})
	return hostclient.New(hc, s.Version)
}
