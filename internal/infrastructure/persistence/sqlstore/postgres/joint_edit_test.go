package postgres

import (
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/testkit/editingtest"
)

func TestJointEditing(t *testing.T) {
	dsn := os.Getenv("CADENZA_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	editingtest.Run(t, func(t *testing.T) storetest.Store { return openReset(t, dsn) })
}
