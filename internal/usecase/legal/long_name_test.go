package legal

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit/memuse"
)

func TestAVeryLongNameIsRefusedAtLittleCost(t *testing.T) {
	name := strings.Repeat("e\u0302\u0301", 200_000)
	report, notice := abuse(), counter()
	report.Name, notice.Name = name, name
	r := &Report{Status: ReportDisabled}
	for what, send := range map[string]func() error{
		"a report":         func() error { _, err := NewReport(report, hosts, monday); return err },
		"a counter-notice": func() error { return r.AddCounter(notice, monday) },
	} {
		var err error
		if n := memuse.Of(func() { err = send() }); !kernel.Is(err, kernel.KindInvalid) || n > 1<<18 {
			t.Errorf("%s with a long name: %d KB, %v", what, n>>10, err)
		}
	}
}
