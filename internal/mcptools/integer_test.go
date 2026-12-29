package mcptools

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestWholeNumberArguments(t *testing.T) {
	for _, remote := range []bool{false, true} {
		cs, b := connect(t, remote)
		for _, n := range []string{"1.0", "10e-1"} {
			r := call(t, cs, "open", json.RawMessage(`{"artifact":"t_1","seconds":`+n+`}`))
			if r.IsError || b.open.Seconds != 1 {
				t.Errorf("open %s: %s", n, text(r))
			}
			r = call(t, cs, "trace", json.RawMessage(`{"artifact":"t_1","before":`+n+`}`))
			if r.IsError {
				t.Errorf("trace %s: %s", n, text(r))
			}
		}
		r := call(t, cs, "post", json.RawMessage(`{"title":"Report","base_version":2.0,"file_refs":[{"size":9007199254740993.0,"type":"image/png","name":"report.png","sha256":"abc"}]}`))
		if r.IsError || b.show.BaseVersion != 2 || len(b.show.FileRefs) != 1 || b.show.FileRefs[0].Size != 9007199254740993 {
			t.Errorf("post with whole numbers: %s", text(r))
		}
		for _, n := range []string{"1.1", "1.00000000000000001", "9223372036854775808.0"} {
			if !call(t, cs, "trace", json.RawMessage(`{"artifact":"t_1","before":`+n+`}`)).IsError {
				t.Errorf("accepted %s", n)
			}
		}
	}
}

func TestTraceNeedsPositiveCursor(t *testing.T) {
	for _, remote := range []bool{false, true} {
		cs, _ := connect(t, remote)
		for _, n := range []int{0, -1} {
			r := call(t, cs, "trace", map[string]any{"artifact": "t_1", "before": n})
			if !r.IsError || !strings.Contains(text(r), "next") {
				t.Errorf("remote %t before %d: %s", remote, n, text(r))
			}
		}
	}
}
