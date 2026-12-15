package legal

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

var (
	hosts = []string{"cadenza.example.com", "api.example.com"}
	// monday is a Monday at noon.
	monday = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
)

func abuse() spec.ReportInput {
	return spec.ReportInput{URL: "https://cadenza.example.com/p/abc", Reason: spec.ReasonPhishing, Name: "Ana",
		Email: "ana@example.com", Details: "asks for bank passwords"}
}

func copyright() spec.ReportInput {
	in := abuse()
	in.Reason, in.GoodFaith, in.Accurate, in.Signature = spec.ReasonCopyright, true, true, "Ana Example"
	return in
}

func counter() spec.CounterInput {
	return spec.CounterInput{Name: "Bo", Email: "bo@example.com", Address: "1 Road, Town", Details: "I wrote it",
		GoodFaithMistake: true, ConsentJurisdiction: true, Signature: "Bo Example"}
}

func TestNewReportAcceptsAbuseAndCopyright(t *testing.T) {
	for _, in := range []spec.ReportInput{abuse(), copyright()} {
		r, err := NewReport(in, hosts, monday)
		if err != nil {
			t.Fatalf("%s: %v", in.Reason, err)
		}
		if r.Path != "/p/abc" || r.Status != spec.ReportReceived || !kernel.HasPrefix(r.ID, "rp") || r.Disables() {
			t.Fatalf("report = %+v", r)
		}
	}
}

func TestNewReportRefusesBadInput(t *testing.T) {
	cases := map[string]func(*spec.ReportInput){
		"unknown reason":      func(in *spec.ReportInput) { in.Reason = "spam" },
		"no name":             func(in *spec.ReportInput) { in.Name = " " },
		"no details":          func(in *spec.ReportInput) { in.Details = "" },
		"bad email":           func(in *spec.ReportInput) { in.Email = "ana at example" },
		"other host":          func(in *spec.ReportInput) { in.URL = "https://evil.example.net/p/abc" },
		"not a URL":           func(in *spec.ReportInput) { in.URL = "/p/abc" },
		"front page":          func(in *spec.ReportInput) { in.URL = "https://cadenza.example.com/" },
		"the API":             func(in *spec.ReportInput) { in.URL = "https://api.example.com/v1/version" },
		"dot-dot to the API":  func(in *spec.ReportInput) { in.URL = "https://api.example.com/p/../v1/me" },
		"the report form":     func(in *spec.ReportInput) { in.URL = "https://cadenza.example.com/report" },
		"too long":            func(in *spec.ReportInput) { in.Details = strings.Repeat("x", maxDetails+1) },
		"NUL byte":            func(in *spec.ReportInput) { in.Name = "a\x00b" },
		"copyright unsigned":  func(in *spec.ReportInput) { in.Reason = spec.ReasonCopyright },
		"copyright no oath":   func(in *spec.ReportInput) { *in = copyright(); in.Accurate = false },
		"copyright no belief": func(in *spec.ReportInput) { *in = copyright(); in.GoodFaith = false },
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
		{spec.ActionDisable, spec.ReportDisabled},
		{spec.ActionRestore, spec.ReportRestored},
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
	if err := r.Decide(spec.ActionRestore, "", monday); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("restore before disable: %v", err)
	}
	if err := r.Decide("delete", "", monday); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("unknown action: %v", err)
	}
	_ = r.Decide(spec.ActionReject, "", monday)
	if err := r.Decide(spec.ActionDisable, "", monday); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("disable after reject: %v", err)
	}
}

func TestCounterWaitsTenBusinessDaysBeforeRestore(t *testing.T) {
	r, _ := NewReport(copyright(), hosts, monday)
	if err := r.AddCounter(counter(), monday); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("counter before takedown: %v", err)
	}
	_ = r.Decide(spec.ActionDisable, "", monday)
	if err := r.AddCounter(counter(), monday); err != nil || r.Status != spec.ReportCountered || !r.Disables() {
		t.Fatalf("counter: %v, %+v", err, r)
	}
	want := monday.AddDate(0, 0, 14) // two full weeks
	if !r.Counter.RestoreAfter.Equal(want) {
		t.Fatalf("restore after %v, want %v", r.Counter.RestoreAfter, want)
	}
	if err := r.Decide(spec.ActionRestore, "", want.Add(-time.Minute)); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("early restore: %v", err)
	}
	if err := r.Decide(spec.ActionRestore, "", want); err != nil || r.Status != spec.ReportRestored {
		t.Fatalf("restore on time: %v", err)
	}
}

func TestCounterNeedsEveryPart(t *testing.T) {
	cases := map[string]func(*spec.CounterInput){
		"no address":       func(in *spec.CounterInput) { in.Address = "" },
		"no signature":     func(in *spec.CounterInput) { in.Signature = "" },
		"no oath":          func(in *spec.CounterInput) { in.GoodFaithMistake = false },
		"no consent":       func(in *spec.CounterInput) { in.ConsentJurisdiction = false },
		"bad email":        func(in *spec.CounterInput) { in.Email = "bo" },
		"address too long": func(in *spec.CounterInput) { in.Address = strings.Repeat("a", maxAddress+1) },
	}
	for name, change := range cases {
		r, _ := NewReport(copyright(), hosts, monday)
		_ = r.Decide(spec.ActionDisable, "", monday)
		in := counter()
		change(&in)
		if err := r.AddCounter(in, monday); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: err = %v, want invalid", name, err)
		}
	}
}

func TestUpholdKeepsContentDown(t *testing.T) {
	r, _ := NewReport(copyright(), hosts, monday)
	_ = r.Decide(spec.ActionDisable, "", monday)
	_ = r.AddCounter(counter(), monday)
	if err := r.Decide(spec.ActionUphold, "court case filed", monday); err != nil || !r.Disables() {
		t.Fatalf("uphold: %v, %+v", err, r)
	}
	if err := r.Decide(spec.ActionRestore, "", monday.AddDate(1, 0, 0)); !kernel.Is(err, kernel.KindConflict) {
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
