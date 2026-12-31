package sqlite

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func openStore(t *testing.T) storetest.Store { return openMemory(t) }

func TestWritesOfAnEndedAccount(t *testing.T) {
	storetest.WritesOfAnEndedAccount(t, openStore, storetest.EndFirst)
}

func TestPostsOfAnEndedSession(t *testing.T) {
	storetest.PostsOfAnEndedSession(t, openStore, storetest.EndFirst)
}

func TestAcksOfAnEndedSession(t *testing.T) {
	storetest.AcksOfAnEndedSession(t, openStore, storetest.EndFirst)
}

func TestAdminsWhoseRoleEnds(t *testing.T) { storetest.AdminsWhoseRoleEnds(t, openStore, nil) }

func TestAllPairsOfChanges(t *testing.T) { storetest.AllPairs(t, openStore(t), 4, 10) }
