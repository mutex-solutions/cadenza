package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// testAccountSettings deletes an account: what it kept in the settings table
// goes with it, and nothing of the server or of another account does, also
// when one id starts with the other or differs only where LIKE would match.
func testAccountSettings(t *testing.T, s Store) {
	gone := []string{"sync:o_1:sources", "file_sender_name:o_1", "file_sender_ok:o_1:ed25519:key", "file_origin:o_1:t_1",
		"file_opened:o_1:hash", "added_later:o_1"}
	kept := []string{"server_mode", "vapid_private", "o_1", "file_sender_name:o_10", "sync:o_10:sources", "sync:oX1:sources",
		"sync:O_1:sources", "file_origin:o_10:o_1", "file_sender_ok:o_10:o_1:key", "file_sender_name:o_"}
	st := s.Settings()
	for _, key := range append(append([]string{}, gone...), kept...) {
		must(t, st.SetSetting(ctx, key, "v"))
	}
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: "o_1", Email: "mai@acme.dev", Role: account.RoleMember, CreatedAt: t0}))
	del := account.Deletion{Owner: "o_1", Email: "changed@acme.dev", Role: account.RoleMember, Actor: "o_1",
		Log: account.Action{ID: "al_1", At: t0, Actor: "o_1", Action: "delete-self", Target: "o_1"}}
	if _, err := s.Archive().DeleteAccount(ctx, del); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a deletion of a changed account: %v", err)
	}
	for _, key := range gone {
		if _, err := st.GetSetting(ctx, key); err != nil {
			t.Fatalf("a refused deletion removed %s: %v", key, err)
		}
	}
	del.Email = "mai@acme.dev"
	_, err := s.Archive().DeleteAccount(ctx, del)
	must(t, err)
	for _, key := range gone {
		if _, err := st.GetSetting(ctx, key); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s outlived its account: %v", key, err)
		}
	}
	for _, key := range kept {
		if _, err := st.GetSetting(ctx, key); err != nil {
			t.Errorf("%s is not the account's and is gone: %v", key, err)
		}
	}
}
