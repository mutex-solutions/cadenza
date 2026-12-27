package sqlite

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func TestKeyUse(t *testing.T) {
	storetest.KeyUse(t, func(t *testing.T) storetest.KeyStore {
		t.Parallel() // each has a database of its own
		return openMemory(t)
	})
}
