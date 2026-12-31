package access_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

func TestPendingPairings(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	empty := pendingPairings(t, e)
	if empty == nil || len(empty) != 0 {
		t.Fatalf("empty pending list = %+v", empty)
	}
	waiting, err := e.Access.PairStart(ctx, "vm-03", access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	if err != nil {
		t.Fatal(err)
	}
	approved, err := e.Access.PairStart(ctx, "box-02", access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.PairStart(ctx, "remote-box", access.PairOrigin{Addr: "203.0.113.9"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.PairApprove(ctx, owner, approved.Code, "box-02"); err != nil {
		t.Fatal(err)
	}
	list := pendingPairings(t, e)
	if len(list) != 1 {
		t.Fatalf("pending = %+v, want only the unapproved private-origin pairing", list)
	}
	checkPendingPairing(t, list[0], waiting)
	e.Clock.Advance(accessdomain.PairingTTL)
	if got := pendingPairings(t, e); len(got) != 0 {
		t.Fatalf("pending after expiry = %+v", got)
	}
}

// The name a waiting machine suggests is cut by characters, like the name it gets.
func TestAWaitingMachinesNameIsCutByCharacters(t *testing.T) {
	e := testkit.New(t)
	name := strings.Repeat("ế", 64)
	if _, err := e.Access.PairStart(ctx, name+"ế", access.PairOrigin{Private: true, Addr: "192.168.1.20"}); err != nil {
		t.Fatal(err)
	}
	if list := pendingPairings(t, e); len(list) != 1 || list[0].Hostname != name {
		t.Fatalf("pending = %+v", list)
	}
}

// A program suggests the name, a person approves it and notifications show it:
// it is one line, with nothing in it that the person can't see.
func TestAMachinesNameHidesNothing(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	start, err := e.Access.PairStart(ctx, "desk\u200b\U000e0041\nall\u202e good ", access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	if err != nil {
		t.Fatal(err)
	}
	if list := pendingPairings(t, e); len(list) != 1 || list[0].Name != "desk all good" {
		t.Errorf("the person is asked about %+v", list)
	}
	got, err := e.Access.PairApprove(ctx, owner, start.Code, "")
	if err != nil || got.Name != "desk all good" {
		t.Errorf("it is called %+v, %v", got, err)
	}
	if err := e.Access.RenameMachine(ctx, person(owner), got.MachineID, "\u200b\u3164"); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("a name nobody sees: %v", err)
	}
	if err := e.Access.RenameMachine(ctx, person(owner), got.MachineID, "رایانه\u200cی من 👩\u200d💻"); err != nil {
		t.Error(err)
	}
	if name, err := e.Access.MachineName(ctx, owner, got.MachineID); err != nil || name != "رایانه\u200cی من 👩\u200d💻" {
		t.Errorf("a Persian name is kept as %q, %v", name, err)
	}
}

// A name of signs that only go onto a letter shows nothing. A person who gives
// one is refused as for an empty one; a program that suggests one pairs all the
// same, and its computer is called as one that suggested none.
func TestAMachinesNameHasALetterThatShows(t *testing.T) {
	const marks = "\u0301 \u0302"
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	start, err := e.Access.PairStart(ctx, marks, access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	if err != nil {
		t.Fatal(err)
	}
	if list := pendingPairings(t, e); len(list) != 1 || list[0].Hostname != "" {
		t.Errorf("the person is asked about %+v", list)
	}
	got, err := e.Access.PairApprove(ctx, owner, start.Code, marks)
	if err != nil || got.Name != "machine" {
		t.Errorf("it is called %+v, %v", got, err)
	}
	if err := e.Access.RenameMachine(ctx, person(owner), got.MachineID, marks); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("a new name that shows nothing: %v", err)
	}
	if err := e.Access.RenameMachine(ctx, person(owner), got.MachineID, "e\u0302\u0323"); err != nil {
		t.Errorf("a letter with marks: %v", err)
	}
}

func TestPendingPairingsEmptyInPublicMode(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	if _, err := e.Access.PairStart(ctx, "vm-03", access.PairOrigin{Private: true, Addr: "192.168.1.20"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Accounts.SetMode(ctx, owner, account.ModePublic); err != nil {
		t.Fatal(err)
	}
	if got := pendingPairings(t, e); len(got) != 0 {
		t.Fatalf("pending in Public mode = %+v, want none", got)
	}
}

func pendingPairings(t *testing.T, e *testkit.Env) []access.PendingPairing {
	t.Helper()
	list, err := e.Access.PendingPairings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return list.Pending
}

func checkPendingPairing(t *testing.T, p access.PendingPairing, start access.PairStartOutput) {
	t.Helper()
	if p.ID != start.PairID || p.Code != start.Code || p.Name != "vm-03" || p.Hostname != "vm-03" || p.ExpiresAt != start.Expires {
		t.Fatalf("pending pairing = %+v, start = %+v", p, start)
	}
}

func TestPendingPairingsCapRowsPerSource(t *testing.T) {
	e := testkit.New(t)
	flood := access.PairOrigin{Private: true, Addr: "192.168.1.66"}
	for i := range 10 {
		if _, err := e.Access.PairStart(ctx, fmt.Sprintf("spam-%d", i), flood); err != nil {
			t.Fatal(err)
		}
	}
	machine, err := e.Access.PairStart(ctx, "build-box", access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	if err != nil {
		t.Fatal(err)
	}
	list := pendingPairings(t, e)
	if len(list) != 4 || !slices.ContainsFunc(list, func(p access.PendingPairing) bool { return p.ID == machine.PairID }) {
		t.Fatalf("pending = %+v, want three rows from the flooding host and the real machine", list)
	}
	e.Clock.Advance(accessdomain.PairingTTL)
	if _, err := e.Access.PairStart(ctx, "spam-again", flood); err != nil {
		t.Fatal(err)
	}
	if got := pendingPairings(t, e); len(got) != 1 || got[0].Hostname != "spam-again" {
		t.Fatalf("after one pairing lifetime = %+v, want the host listed again", got)
	}
}

// The cap counts a source's live rows exactly: once one of its rows is
// approved, it may list another at once, and a source with fewer rows is
// listed first. The stored source is a hash, never the address.
func TestPendingPairingsCountLiveRowsAndListFewerFirst(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	flood := access.PairOrigin{Private: true, Addr: "192.168.1.66"}
	var first access.PairStartOutput
	for i := range 3 {
		out, err := e.Access.PairStart(ctx, fmt.Sprintf("spam-%d", i), flood)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = out
		}
	}
	if _, err := e.Access.PairApprove(ctx, owner, first.Code, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.PairStart(ctx, "spam-3", flood); err != nil {
		t.Fatal(err)
	}
	lone, err := e.Access.PairStart(ctx, "build-box", access.PairOrigin{Private: true, Addr: "fd00::20"})
	if err != nil {
		t.Fatal(err)
	}
	list := pendingPairings(t, e)
	if len(list) != 4 || list[0].ID != lone.PairID {
		t.Fatalf("pending = %+v, want the lone machine first, then the host's three live rows", list)
	}
	p, err := e.Store.Access().GetPairing(ctx, lone.PairID)
	if err != nil || p.Source == "" || strings.Contains(p.Source, "fd00") {
		t.Fatalf("stored source = %q, %v", p.Source, err)
	}
}
