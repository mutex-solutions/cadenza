package access_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

func TestPairingCodeGuessesAreLimitedPerAccount(t *testing.T) {
	e := testkit.New(t)
	start, err := e.Access.PairStart(ctx, "victim-laptop", access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	if err != nil {
		t.Fatal(err)
	}
	for range 10 {
		_, err := e.Access.PairApprove(ctx, "o_attacker", "ZZZ-ZZZ", "")
		wantKind(t, err, kernel.KindNotFound)
	}
	_, err = e.Access.PairApprove(ctx, "o_attacker", start.Code, "")
	wantKind(t, err, kernel.KindForbidden)
	if _, err := e.Access.PairApprove(ctx, "o_owner", start.Code, ""); err != nil {
		t.Fatalf("another account's guesses don't stop the owner: %v", err)
	}
	e.Clock.Advance(10 * time.Minute)
	_, err = e.Access.PairApprove(ctx, "o_attacker", "ZZZ-ZZZ", "")
	wantKind(t, err, kernel.KindNotFound)
}

func TestDeviceCodeGuessesAreLimitedPerAccount(t *testing.T) {
	e := testkit.New(t)
	e.Access.EnableLocalMode("cz_ck_test")
	for range 10 {
		_, err := e.Access.ApproveDevice(ctx, "o_owner", "ZZZ-ZZZ")
		wantKind(t, err, kernel.KindNotFound)
	}
	req, err := e.Access.RequestDevice(ctx, "Tablet")
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.Access.ApproveDevice(ctx, "o_owner", req.Code)
	wantKind(t, err, kernel.KindForbidden)
}
