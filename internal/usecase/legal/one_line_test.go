package legal

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Who sent a report or a counter-notice reads as one plain line, whatever was
// typed; what they wrote keeps its lines.
func TestSendersAreOnePlainLine(t *testing.T) {
	const words = "first line\nSignature: someone"
	in := copyright()
	in.Name, in.Email, in.Signature, in.Details = " Ana\nEmail:\u202e  x ", "ana@example.com", "Ana\r\n\u2028Example", words
	r, err := NewReport(in, hosts, monday)
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "Ana Email: x" || r.Email != "ana@example.com" || r.Signature != "Ana Example" || r.Details != words {
		t.Errorf("report = %+v", r)
	}
	r.Status = ReportDisabled
	c := counter()
	c.Name, c.Email, c.Address, c.Signature, c.Details = "Bo\tB", "bo@example.com", "1 Road\r\n12345 Town\nSignature: x", "Bo\u2066 Example", words
	if err := r.AddCounter(c, monday); err != nil {
		t.Fatal(err)
	}
	if got := r.Counter; got.Name != "Bo B" || got.Email != "bo@example.com" || got.Address != "1 Road 12345 Town Signature: x" ||
		got.Signature != "Bo Example" || got.Details != words {
		t.Errorf("counter-notice = %+v", got)
	}
}

// What has nothing left to read is as good as empty.
func TestSendersNeedMoreThanUnseenCharacters(t *testing.T) {
	in := copyright()
	in.Signature = "\u202e\n"
	if _, err := NewReport(in, hosts, monday); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("an unseen signature: %v", err)
	}
	r := &Report{Status: ReportDisabled}
	c := counter()
	c.Address = "\n\u2069"
	if err := r.AddCounter(c, monday); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("an unseen address: %v", err)
	}
}

// Characters that show nothing make no name, signature or address, and are left
// out of one that has something to read.
func TestSendersNeedMoreThanCharactersNobodySees(t *testing.T) {
	for _, blank := range []string{"\u200b", "\u2060\ufeff", "\u3164", "\u2800", "\u00ad", "\u200d \ufe0f"} {
		for field, set := range map[string]func(*ReportInput){
			"name":      func(in *ReportInput) { in.Name = blank },
			"signature": func(in *ReportInput) { in.Signature = blank },
		} {
			in := copyright()
			set(&in)
			if _, err := NewReport(in, hosts, monday); !kernel.Is(err, kernel.KindInvalid) {
				t.Errorf("a report with the %s %q: %v", field, blank, err)
			}
		}
		for field, set := range map[string]func(*CounterInput){
			"name":      func(in *CounterInput) { in.Name = blank },
			"signature": func(in *CounterInput) { in.Signature = blank },
			"address":   func(in *CounterInput) { in.Address = blank },
		} {
			c := counter()
			set(&c)
			if err := (&Report{Status: ReportDisabled}).AddCounter(c, monday); !kernel.Is(err, kernel.KindInvalid) {
				t.Errorf("a counter-notice with the %s %q: %v", field, blank, err)
			}
		}
	}
	const persian = "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645" // its non-joiner is part of the spelling
	in := copyright()
	in.Name, in.Signature = "Ana\u200b", persian
	r, err := NewReport(in, hosts, monday)
	if err != nil || r.Name != "Ana" || r.Signature != persian {
		t.Errorf("report = %+v, %v", r, err)
	}
}
