package harness

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

type sentPublic struct{ sharing.Accounts }

func (sentPublic) Public() bool { return true }

// In readAccounts only the first person has contacts. Send from the second.
func checkSentProfiles(t *testing.T, people []sharingAccount, path string) {
	ctx := t.Context()
	n := len(people) - 1
	counter := sqlcount.New(time.Second)
	st, err := openSharingStore(ctx, path, counter.Wrap)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	owner := kernel.OwnerID(people[1].id)
	now := time.Unix(1700000000, 0)
	svc := sharing.NewService(sharing.Deps{Accounts: sentPublic{}, Store: st.Sharing(), Clock: kernel.NewFakeClock(now)})
	original := sharingdomain.Original{Owner: owner, ArtifactID: kernel.NewID("t"), Title: "Trip", Version: 1}
	var recipients []string
	for i, p := range people {
		if i == 1 {
			continue
		}
		s := sharingdomain.NewSent(original, sharingdomain.AudiencePerson, false, now.Add(time.Duration(i)*time.Second))
		s.CopyID = kernel.NewID("c")
		s.Recipient = kernel.OwnerID(p.id)
		s.To = "@" + p.name
		recipients = append(recipients, p.id)
		if err := st.Sharing().CreateSent(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	call := traceCall()
	got, err := svc.People(sqlcount.WithCall(ctx, &call.Call), owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.SentTo) != n {
		t.Fatalf("got %d recipients, want %d", len(got.SentTo), n)
	}
	for i, person := range got.SentTo {
		if person.ID != recipients[n-1-i] {
			t.Fatalf("recipient %d is out of send order", i)
		}
	}
	if call.Statements() > 8 {
		t.Errorf("People: %d statements for %d recipients, want at most 8", call.Statements(), n)
	}
}
