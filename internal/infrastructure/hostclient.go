package infrastructure

import (
	"github.com/mutex-solutions/cadenza/internal/infrastructure/hostclient"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// NewHostClient is how this server reaches share hosts (sharing.Remote).
func NewHostClient(s Settings) sharing.Remote {
	return hostclient.New(nil, s.Version)
}
