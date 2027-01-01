package postgres

import (
	"net"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/testkit/sharemail"
)

// inBubble opens stores inside testing/synctest. The resolver is used once
// before: what it makes at its first use would belong to one test's bubble.
func inBubble(t *testing.T) func(*testing.T) storetest.Store {
	t.Helper()
	openEmpty(t).Close()
	_, _ = net.DefaultResolver.LookupHost(t.Context(), "localhost")
	return openStore
}

func TestAnEmailGoesOutOnlyWhileItHolds(t *testing.T) { sharemail.Reasons(t, inBubble(t)) }

func TestAnEmailIsAskedAboutBeforeEachTry(t *testing.T) { sharemail.Moments(t, inBubble(t)) }

func TestACodeGoesOutOnlyWhileItHolds(t *testing.T) { sharemail.Codes(t, inBubble(t)) }

func TestEmailsInRandomOrders(t *testing.T) { sharemail.Orders(t, 100, false, inBubble(t)) }

func TestReadsAtOneMoment(t *testing.T) { storetest.ReadsAtOneMoment(t, openEmpty(t)) }
