package sqlite

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// Stopping the invitations to an address doesn't read everybody's.
func TestStoppingInvitesReadsOnlyThoseToTheAddress(t *testing.T) {
	s := openMemory(t)
	for q, want := range storetest.InviteIndexes {
		if got := planOf(t, s, storetest.NamedQuery(t, q[0], q[1], "'5'")); !strings.Contains(got, want) {
			t.Errorf("%s doesn't use %s:\n%s", q[1], want, got)
		}
	}
}
