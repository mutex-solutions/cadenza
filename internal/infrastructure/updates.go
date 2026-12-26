package infrastructure

import (
	"github.com/mutex-solutions/cadenza/internal/infrastructure/updatecheck"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// NewUpdates asks the project for the newest version, or is nil in a build
// without a signing key: every build but a release's.
func NewUpdates(s Settings) account.Updates {
	if c := updatecheck.New(s.Version, s.InstallMethod); c != nil {
		return c
	}
	return nil
}
