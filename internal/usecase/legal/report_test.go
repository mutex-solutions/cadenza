package legal

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

var (
	hosts = []string{"cadenza.example.com", "api.example.com"}
	// monday is a Monday at noon.
	monday = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
)

func abuse() ReportInput {
	return ReportInput{URL: "https://cadenza.example.com/p/abc", Reason: ReasonPhishing, Name: "Ana",
		Email: "ana@example.com", Details: "asks for bank passwords"}
}

func copyright() ReportInput {
	in := abuse()
	in.Reason, in.GoodFaith, in.Accurate, in.Signature = ReasonCopyright, true, true, "Ana Example"
	return in
}

func counter() CounterInput {
	return CounterInput{Name: "Bo", Email: "bo@example.com", Address: "1 Road, Town", Details: "I wrote it",
		GoodFaithMistake: true, ConsentJurisdiction: true, Signature: "Bo Example"}
}

func TestNewReportAcceptsAbuseAndCopyright(t *testing.T) {
	for _, in := range []ReportInput{abuse(), copyright()} {
		r, err := NewReport(in, hosts, monday)
		if err != nil {
			t.Fatalf("%s: %v", in.Reason, err)
		}
		if r.Path != "/p/abc" || r.Status != ReportReceived || !kernel.HasPrefix(r.ID, "rp") || r.Disables() {
			t.Fatalf("report = %+v", r)
		}
	}
}

func TestNewReportRefusesBadInput(t *testing.T) {
	cases := map[string]func(*ReportInput){
		"unknown reason":      func(in *ReportInput) { in.Reason = "spam" },
		"no name":             func(in *ReportInput) { in.Name = " " },
		"no details":          func(in *ReportInput) { in.Details = "" },
		"bad email":           func(in *ReportInput) { in.Email = "ana at example" },
		"other host":          func(in *ReportInput) { in.URL = "https://evil.example.net/p/abc" },
		"not a URL":           func(in *ReportInput) { in.URL = "/p/abc" },
		"front page":          func(in *ReportInput) { in.URL = "https://cadenza.example.com/" },
		"the API":             func(in *ReportInput) { in.URL = "https://api.example.com/api/v1/version" },
		"dot-dot to the API":  func(in *ReportInput) { in.URL = "https://api.example.com/p/../api/v1/me" },
		"the report form":     func(in *ReportInput) { in.URL = "https://cadenza.example.com/report" },
		"too long":            func(in *ReportInput) { in.Details = strings.Repeat("x", maxDetails+1) },
		"NUL byte":            func(in *ReportInput) { in.Name = "a\x00b" },
		"copyright unsigned":  func(in *ReportInput) { in.Reason = ReasonCopyright },
		"copyright no oath":   func(in *ReportInput) { *in = copyright(); in.Accurate = false },
		"copyright no belief": func(in *ReportInput) { *in = copyright(); in.GoodFaith = false },
	}
	for name, change := range cases {
		in := abuse()
		change(&in)
		if _, err := NewReport(in, hosts, monday); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: err = %v, want invalid", name, err)
		}
	}
}

func TestTargetPathIsCleanedAndHostIsCaseBlind(t *testing.T) {
	p, err := TargetPath("https://CADENZA.example.com/p/abc/./x/../?q=1#frag", hosts)
	if err != nil || p != "/p/abc" {
		t.Fatalf("path = %q, %v", p, err)
	}
}

func TestDecideMovesThroughTheStates(t *testing.T) {
	steps := []struct{ action, want string }{
		{ActionDisable, ReportDisabled},
		{ActionRestore, ReportRestored},
	}
	r, _ := NewReport(abuse(), hosts, monday)
	for _, s := range steps {
		if err := r.Decide(s.action, "checked", monday); err != nil || r.Status != s.want {
			t.Fatalf("%s: status %s, %v", s.action, r.Status, err)
		}
	}
	if r.DecidedAt != monday || r.Note != "checked" {
		t.Fatalf("decision not recorded: %+v", r)
	}
}

func TestDecideRefusesWrongMoves(t *testing.T) {
	r, _ := NewReport(abuse(), hosts, monday)
	if err := r.Decide(ActionRestore, "", monday); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("restore before disable: %v", err)
	}
	if err := r.Decide("delete", "", monday); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("unknown action: %v", err)
	}
	_ = r.Decide(ActionReject, "", monday)
	if err := r.Decide(ActionDisable, "", monday); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("disable after reject: %v", err)
	}
}

func TestCounterWaitsTenBusinessDaysBeforeRestore(t *testing.T) {
	r, _ := NewReport(copyright(), hosts, monday)
	if err := r.AddCounter(counter(), monday); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("counter before takedown: %v", err)
	}
	_ = r.Decide(ActionDisable, "", monday)
	if err := r.AddCounter(counter(), monday); err != nil || r.Status != ReportCountered || !r.Disables() {
		t.Fatalf("counter: %v, %+v", err, r)
	}
	want := monday.AddDate(0, 0, 14) // two full weeks
	if !r.Counter.RestoreAfter.Equal(want) {
		t.Fatalf("restore after %v, want %v", r.Counter.RestoreAfter, want)
	}
	if err := r.Decide(ActionRestore, "", want.Add(-time.Minute)); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("early restore: %v", err)
	}
	if err := r.Decide(ActionRestore, "", want); err != nil || r.Status != ReportRestored {
		t.Fatalf("restore on time: %v", err)
	}
}

func TestCounterNeedsEveryPart(t *testing.T) {
	cases := map[string]func(*CounterInput){
		"no address":       func(in *CounterInput) { in.Address = "" },
		"no signature":     func(in *CounterInput) { in.Signature = "" },
		"no oath":          func(in *CounterInput) { in.GoodFaithMistake = false },
		"no consent":       func(in *CounterInput) { in.ConsentJurisdiction = false },
		"bad email":        func(in *CounterInput) { in.Email = "bo" },
		"address too long": func(in *CounterInput) { in.Address = strings.Repeat("a", maxAddress+1) },
	}
	for name, change := range cases {
		r, _ := NewReport(copyright(), hosts, monday)
		_ = r.Decide(ActionDisable, "", monday)
		in := counter()
		change(&in)
		if err := r.AddCounter(in, monday); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: err = %v, want invalid", name, err)
		}
	}
}

func TestUpholdKeepsContentDown(t *testing.T) {
	r, _ := NewReport(copyright(), hosts, monday)
	_ = r.Decide(ActionDisable, "", monday)
	_ = r.AddCounter(counter(), monday)
	if err := r.Decide(ActionUphold, "court case filed", monday); err != nil || !r.Disables() {
		t.Fatalf("uphold: %v, %+v", err, r)
	}
	if err := r.Decide(ActionRestore, "", monday.AddDate(1, 0, 0)); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("restore after uphold: %v", err)
	}
}

func TestAddBusinessDaysSkipsWeekends(t *testing.T) {
	friday := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	if got := AddBusinessDays(friday, 1); got.Weekday() != time.Monday || got.Day() != 21 {
		t.Fatalf("Friday + 1 = %v", got)
	}
	if got := AddBusinessDays(friday, 0); !got.Equal(friday) {
		t.Fatalf("+0 = %v", got)
	}
}

// The form counts characters: a Vietnamese name may be as long as an English one.
func TestAReportersNameIsCountedInCharacters(t *testing.T) {
	in := copyright()
	in.Name, in.Signature = strings.Repeat("ế", maxShort), strings.Repeat("ế", maxShort)
	if _, err := NewReport(in, hosts, monday); err != nil {
		t.Errorf("a name of %d characters: %v", maxShort, err)
	}
	in.Name += "ế"
	if _, err := NewReport(in, hosts, monday); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("a name of %d characters: %v", maxShort+1, err)
	}
}

// The note on a decision counts characters, like the form it answers.
func TestADecisionsNoteIsCountedInCharacters(t *testing.T) {
	r, _ := NewReport(copyright(), hosts, monday)
	note := strings.Repeat("ế", maxDetails)
	if err := r.Decide(ActionDisable, note+"ế", monday); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("a note of %d characters: %v", maxDetails+1, err)
	}
	if err := r.Decide(ActionDisable, note, monday); err != nil {
		t.Errorf("a note of %d characters: %v", maxDetails, err)
	}
}

func TestComposedReporter(t *testing.T) {
	in := abuse()
	in.Name = strings.Repeat("e\u0302\u0301", maxShort)
	r, err := NewReport(in, hosts, monday)
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != strings.Repeat("ế", maxShort) {
		t.Error("reporter's name not composed")
	}
}

func TestReportEmailPunctuation(t *testing.T) {
	for _, address := range []string{"ana?cc=x@example.com", "a&b@example.com", "ana%20@example.com"} {
		if checkEmail(address) == nil {
			t.Errorf("accepted %q", address)
		}
	}
}
