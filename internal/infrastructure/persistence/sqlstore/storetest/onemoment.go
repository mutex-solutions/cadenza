package storetest

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// ReadsAtOneMoment checks that InRead sees nothing written while it runs. s must
// have a connection for each: SQLite in a file, not in memory.
func ReadsAtOneMoment(t *testing.T, s Store) {
	ctx, at := context.Background(), time.UnixMilli(1_700_000_000_000)
	const email, hash = "ana@example.com", "made-up hash"
	must(t, s.Sharing().InRead(ctx, func(r sharing.Repo) error {
		for range 2 {
			if stopped, err := r.InviteStopped(ctx, email); err != nil || stopped {
				t.Errorf("sharing: stopped %v, %v in the same read", stopped, err)
			}
			must(t, s.Account().AddInviteStop(ctx, email, at))
		}
		return nil
	}))
	if stopped, err := s.Sharing().InviteStopped(ctx, email); err != nil || !stopped {
		t.Errorf("stopped %v, %v after it", stopped, err)
	}
	must(t, s.Access().InRead(ctx, func(r access.Repo) error {
		for range 2 {
			if _, err := r.SigninSettings(ctx); !kernel.Is(err, kernel.KindNotFound) {
				t.Errorf("access: settings in the same read: %v", err)
			}
			must(t, s.Access().SaveSigninSettings(ctx, []byte(`{}`), at))
		}
		return nil
	}))
}
