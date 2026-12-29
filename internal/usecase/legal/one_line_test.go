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
