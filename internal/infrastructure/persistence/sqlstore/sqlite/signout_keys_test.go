package sqlite

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store"
)

// Signing out looks only at the account's own requests and devices.
func TestSigningOutFindsKeysByTheirAccount(t *testing.T) {
	s := openMemory(t)
	values := strings.NewReplacer("$1", "'1'", "$2", "'o'")
	for name, q := range map[string]string{
		"closing": values.Replace(store.CloseGivenSQL([]string{"'d_1'", "'d_2'"})),
		"locking": values.Replace(store.LockGivenSQL),
	} {
		got := planOf(t, s, q)
		if strings.Contains(got, "SCAN key_requests") || strings.Contains(got, "SCAN signin_devices") || !strings.Contains(got, "key_requests_") {
			t.Errorf("%s:\n%s", name, got)
		}
		t.Logf("%s:\n%s", name, got)
	}
}
