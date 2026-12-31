package postgres

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func TestInviteEmailAskedAtOnce(t *testing.T) {
	storetest.InviteEmailAskedAtOnce(t, openEmpty(t), func(press func()) { press() })
}

func TestJoinInTwoTabs(t *testing.T) {
	open := func(t *testing.T) storetest.Store { return openEmpty(t) }
	storetest.JoinInTwoTabs(t, open, func(press func()) { press() })
}
