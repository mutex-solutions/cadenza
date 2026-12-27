package notify_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

func TestKeyRegistrationAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.db")
	register := func(signIn, body string, want bool) string {
		t.Helper()
		s, err := sqlite.Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		e := testkit.NewOn(t, s)
		var in notify.DeviceInput
		if err := json.Unmarshal([]byte(body), &in); err != nil {
			t.Fatal(err)
		}
		out, err := e.Notify.Register(t.Context(), "o_test", signIn, in)
		if err != nil {
			t.Fatal(err)
		}
		d, err := s.Notify().GetDevice(t.Context(), "o_test", out.DeviceID)
		if err != nil || d.SignIn != signIn || d.Keys != want {
			t.Fatalf("want sign-in %s, keys %t: got %+v, %v", signIn, want, d, err)
		}
		return out.DeviceID
	}
	const capable = `{"provider":"webpush","token":"same","keys":true}`
	id := register("si_a", capable, true)
	if register("si_b", `{"provider":"webpush","token":"same"}`, false) != id ||
		register("si_b", capable, true) != id ||
		register("si_b", `{"provider":"webpush","token":"same","keys":false}`, false) != id {
		t.Fatal("re-registering the same token created another device")
	}
	if register("si_b", capable, true) != id || register("si_b", `{"provider":"webpush","token":"new"}`, false) == id {
		t.Fatal("only the replacement token should get a new device")
	}
}
