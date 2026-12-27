package sqlite

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func TestAgentKeyRowsStayOnTheServer(t *testing.T) {
	s := openMemory(t)
	storetest.KeyRows(t, s, s.p.Write)
}

func TestAgentKeyQueries(t *testing.T) {
	storetest.KeyQueries(t, openMemory(t).p)
}
