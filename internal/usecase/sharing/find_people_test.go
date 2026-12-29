package sharing_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// The people field looks past people it leaves out, however many come first:
// here suspended ones, more than it reads at once.
func TestThePeopleFieldLooksPastThoseItLeavesOut(t *testing.T) {
	f := setup(t)
	for i := range 2*sharingdomain.HandlesOffered + 5 {
		who, _ := f.Person(t, fmt.Sprintf("team.a%02d", i))
		must(t, f.Accounts.Suspend(ctx, f.ana, who, account.SuspendInput{Suspended: true}))
	}
	f.Person(t, "team.zoe")
	if got := handles(f.find(t, f.everybody(), f.ana, "team")); !slices.Equal(got, []string{"team.zoe"}) {
		t.Errorf("found %v", got)
	}
}

// Somebody who blocked ana is found by the name she knows, not by a later one.
func TestThePeopleFieldKnowsABlockerByTheNameOfThen(t *testing.T) {
	f := setup(t)
	f.named(t, f.bao, "Bảo Lê")
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
	f.named(t, f.bao, "Quiet Person")
	for q, want := range map[string][]string{"le": {"bao"}, "bao": {"bao"}, "quiet": nil} {
		if got := handles(f.find(t, f.everybody(), f.ana, q)); !slices.Equal(got, want) {
			t.Errorf("%q finds %v, want %v", q, got, want)
		}
	}
	if got := handles(f.find(t, f.everybody(), f.chi, "quiet")); !slices.Equal(got, []string{"bao"}) {
		t.Errorf("chi finds %v", got)
	}
}

// More words than the database is asked for are all looked at.
func TestThePeopleFieldWantsEveryWord(t *testing.T) {
	f := setup(t)
	for i, last := range []string{"nine", "ten"} {
		who, _ := f.Person(t, fmt.Sprintf("many%d", i))
		f.named(t, who, "a1 a2 a3 a4 a5 a6 a7 a8 "+last)
	}
	if got := f.find(t, f.everybody(), f.ana, strings.Join([]string{"a1 a2 a3 a4 a5 a6 a7 a8", "ten"}, " ")); len(got) != 1 || kernel.OwnerID(got[0].Handle) != "many1" {
		t.Errorf("found %+v", got)
	}
}
