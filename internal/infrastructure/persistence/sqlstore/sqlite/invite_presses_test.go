package sqlite

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// One press writes at a time here: the other comes once the first is done.
func TestInviteEmailAskedAtOnce(t *testing.T) {
	s, _ := openFile(t)
	storetest.InviteEmailAskedAtOnce(t, s, func(press func()) { go press() })
}

func TestJoinInTwoTabs(t *testing.T) {
	open := func(t *testing.T) storetest.Store { s, _ := openFile(t); return s }
	storetest.JoinInTwoTabs(t, open, func(press func()) { go press() })
}
