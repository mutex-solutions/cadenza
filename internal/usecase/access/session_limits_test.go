package access_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// A machine starts hundreds of sessions a minute and no more; asking again for
// a session it has never counts, and other machines are not held up.
func TestAMachineStartsOnlySoManySessionsAMinute(t *testing.T) {
	const most = 300
	e := testkit.New(t)
	busy, err := e.Access.Authenticate(ctx, e.Machine(t, "busy"))
	must(t, err)
	other, err := e.Access.Authenticate(ctx, e.Machine(t, "other"))
	must(t, err)
	start := func(m *accessdomain.Principal, id string) error {
		_, err := e.Access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: id})
		return err
	}
	for i := range most {
		must(t, start(busy, fmt.Sprintf("s-%d", i)))
		must(t, start(busy, "s-0"))
	}
	if err := start(busy, "one-more"); !kernel.Is(err, kernel.KindRateLimited) {
		t.Fatalf("session %d in a minute: %v", most+1, err)
	}
	must(t, start(busy, "s-1"))
	must(t, start(other, "one-more"))
	e.Clock.Advance(time.Minute)
	must(t, start(busy, "one-more"))
}

// Sessions nobody used for three months go when nothing refers to them. One
// the owner ended stays, so that its id gets no new key on that machine.
func TestUnusedSessionsAreCleanedUp(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	m, err := e.Access.Authenticate(ctx, e.Machine(t, "laptop"))
	must(t, err)
	start := func(id string) (access.SessionKeyOutput, error) {
		return e.Access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: id})
	}
	left, err := start("left")
	must(t, err)
	ended, err := start("ended")
	must(t, err)
	must(t, e.Access.RevokeSession(ctx, owner, ended.SessionID))
	e.Clock.Advance(89 * 24 * time.Hour)
	recent, err := start("recent")
	must(t, err)
	if n, err := e.Access.CleanSessions(ctx); err != nil || n != 0 {
		t.Fatalf("after 89 days: %d deleted, %v", n, err)
	}
	e.Clock.Advance(2 * 24 * time.Hour)
	if n, err := e.Access.CleanSessions(ctx); err != nil || n != 1 {
		t.Fatalf("after 91 days: %d deleted, %v", n, err)
	}
	if _, err := e.Access.Session(ctx, owner, left.SessionID); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("the unused session: %v", err)
	}
	if _, err := e.Access.Session(ctx, owner, recent.SessionID); err != nil {
		t.Errorf("the one used lately: %v", err)
	}
	if _, err := start("ended"); err == nil {
		t.Error("a session the owner ended got a new key")
	}
	if again, err := start("left"); err != nil || again.SessionID == left.SessionID {
		t.Errorf("the unused id starts afresh: %+v %v", again, err)
	}
}
