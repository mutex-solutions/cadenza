package legal

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Reports about private links that show nothing share one limit: a further one
// is answered like any other and takes the place of the oldest, an ordinary
// report before a legal notice. What shows something keeps every report.
func TestReportsAboutNothingShareOneLimit(t *testing.T) {
	s, n, logs := newNotified(t, nil)
	live := map[string]bool{"/s/real": true}
	s.d.CheckTarget = func(_ context.Context, path string) (Shown, error) {
		if live[path] {
			return Shown{Version: 1, At: monday}, nil
		}
		return Shown{}, kernel.NotFound("no such page")
	}
	send := notices(t, s)
	report := func(reason, path string) string {
		t.Helper()
		out, err := send(reason, path, "words")
		if err != nil || out.Status != ReportReceived {
			t.Fatalf("%s: %+v, %v", path, out, err)
		}
		if _, err := s.get(t.Context(), out.ID); err != nil {
			t.Fatalf("%s is not stored: %v", path, err)
		}
		return out.ID
	}
	kept := map[string]string{
		"a real page's":                  report(ReasonOther, "/s/real"),
		"a legal notice":                 report(ReasonCopyright, "/s/claimed"),
		"one whose page shows again":     report(ReasonOther, "/s/later"),
		"a decided one about no address": report(ReasonOther, "/s/decided"),
	}
	if _, err := s.Decide(t.Context(), kept["a decided one about no address"], DecideReportInput{Action: ActionReject}); err != nil {
		t.Fatal(err)
	}
	live["/s/later"] = true
	oldest := report(ReasonOther, "/s/first")
	for i := range maxMissing + 20 {
		report(ReasonOther, fmt.Sprintf("/s/made-up-%d", i))
	}
	kept["the newest page's"] = report(ReasonOther, "/s/real")
	if _, err := s.get(t.Context(), oldest); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("the oldest about nothing: %v, want it dropped", err)
	}
	if !strings.Contains(logs.String(), "path=/s/first") || !strings.Contains(logs.String(), "a report was dropped") {
		t.Error("the log doesn't say what was dropped")
	}
	for range maxNotices {
		report(ReasonIllegal, "/s/one-address")
	}
	if _, err := send(ReasonIllegal, "/s/one-address", "one more"); !kernel.HasReason(err, kernel.ReasonTooMany) {
		t.Errorf("one notice too many about an address that shows nothing: %v, want what a real page answers", err)
	}
	for what, id := range kept {
		if _, err := s.get(t.Context(), id); err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
	if want := maxMissing + 3; len(n.repo.reports) != want { // the two about the real page and the decided one
		t.Errorf("%d reports kept, want %d", len(n.repo.reports), want)
	}
}
