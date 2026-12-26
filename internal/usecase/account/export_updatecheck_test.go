package account

import (
	"context"
	"sync"
	"time"
)

// LookForUpdate is one look of RunUpdateCheck.
var LookForUpdate = (*Service).lookForUpdate

// UpdateTimes replaces how long s has been running and how it waits.
func UpdateTimes(s *Service, running func() time.Duration, pause func(context.Context, time.Duration) error) {
	s.running, s.updatePause = running, pause
}

// UpdateLock replaces the lock that a request on its way holds.
func UpdateLock(s *Service, l sync.Locker) { s.updateMu = l }
