package legal

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// overtakenRepo lets another admin decide right before the next decision is
// stored: both read the report as it was.
type overtakenRepo struct {
	*memRepo
	other func()
}

func (o *overtakenRepo) UpdateReport(ctx context.Context, r *Report, from string) error {
	if other := o.other; other != nil {
		o.other = nil
		other()
	}
	return o.memRepo.UpdateReport(ctx, r, from)
}

// Two admins press at the same moment. The same decision is one decision, told
// and emailed once; a different one hears where the report stands.
func TestTwoAdminsDecideAtTheSameMoment(t *testing.T) {
	for name, c := range map[string]struct{ first, second, says string }{
		"the same":           {ActionDisable, ActionDisable, ""},
		"the same, rejected": {ActionReject, ActionReject, ""},
		"another":            {ActionReject, ActionDisable, "it was rejected already"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			s, n, told, _ := newTold(t, nil, nil)
			readers := 0
			s.d.TellReaders = func(context.Context, string) error { readers++; return nil }
			out, err := s.Report(ctx, abuse())
			if err != nil {
				t.Fatal(err)
			}
			var won OperatorReport
			s.d.Store = &overtakenRepo{memRepo: n.repo, other: func() {
				if won, err = s.Decide(ctx, out.ID, DecideReportInput{Action: c.first, Note: "first"}); err != nil {
					t.Fatal(err)
				}
			}}
			got, err := s.Decide(ctx, out.ID, DecideReportInput{Action: c.second, Note: "second"})
			if c.says != "" {
				if !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), c.says) {
					t.Fatalf("the second admin hears %v", err)
				}
			} else if err != nil || got.Status != won.Status || got.Note != "first" {
				t.Fatalf("the second admin gets %+v, %v", got, err)
			}
			times := 0
			if c.first == ActionDisable {
				times = 1
			}
			if len(*told) != times || len(n.down) != times || readers != times {
				t.Errorf("told %d times, emailed %d, readers %d; want %d", len(*told), len(n.down), readers, times)
			}
		})
	}
}

// Someone answers the takedown while an admin upholds it: the admin hears of
// the answer before they decide.
func TestADecisionWaitsForWhatArrivedMeanwhile(t *testing.T) {
	ctx := context.Background()
	s, n, _, _ := newTold(t, nil, nil)
	out, err := s.Report(ctx, abuse())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Decide(ctx, out.ID, DecideReportInput{Action: ActionDisable}); err != nil {
		t.Fatal(err)
	}
	s.d.Store = &overtakenRepo{memRepo: n.repo, other: func() {
		if _, err := s.Counter(ctx, out.ID, counter()); err != nil {
			t.Fatal(err)
		}
	}}
	_, err = s.Decide(ctx, out.ID, DecideReportInput{Action: ActionUphold})
	if !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "a counter-notice arrived") {
		t.Fatalf("upholding hears %v", err)
	}
}

// The deciding admin's note can name the reporter too, so an admin whose page
// was reported doesn't get it.
func TestAReportedAdminDoesNotGetTheDecidingAdminsNote(t *testing.T) {
	ctx := context.Background()
	s, _, _, _ := newTold(t, nil, nil)
	s.d.PageOwner = func(context.Context, string) (kernel.OwnerID, error) { return "o_boss", nil }
	s.d.OtherAdmin = func(context.Context, kernel.OwnerID) (bool, error) { return true, nil }
	out, err := s.Report(ctx, abuse())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DecideAs(ctx, "o_other", out.ID, DecideReportInput{Action: ActionDisable, Note: "Phương asked for it"}); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListAs(ctx, "o_boss", ReportsQuery{})
	if err != nil || !list.Reports[0].Own || list.Reports[0].Note != "" {
		t.Fatalf("%+v, %v", list.Reports, err)
	}
	one, err := s.ViewAs(ctx, "o_boss", out.ID)
	if err != nil || one.Note != "" {
		t.Fatalf("%+v, %v", one, err)
	}
}
