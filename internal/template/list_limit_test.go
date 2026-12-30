package template

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"
)

func TestCountIncomingParts(t *testing.T) {
	raw := []byte(`{"slots":[` + strings.Repeat("{},", 64999) + `{}]}`)
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	err := CheckBounds(raw)
	runtime.ReadMemStats(&b)
	t.Logf("%d bytes", b.TotalAlloc-a.TotalAlloc)
	if err == nil || b.TotalAlloc-a.TotalAlloc > 4<<20 {
		t.Error("did not count before decoding")
	}
	// A file in a later slot is still in use on a stored page.
	raw = []byte(`{"slots":[` + strings.Repeat("{},", MaxViewParts) + `{"block":"image","value":{"file":{"sha256":"kept"}}}]}`)
	var v View
	if json.Unmarshal(raw, &v) != nil || len(v.Slots) != MaxViewParts+1 {
		t.Error("stored view lost parts")
	}
	if files := ViewFiles(raw); len(files) != 1 || files[0].SHA256 != "kept" {
		t.Error("stored view lost its file")
	}
}

func TestCountNewDefinitions(t *testing.T) {
	for _, key := range []string{"slots", "fields"} {
		raw := []byte(`{"` + key + `":[` + strings.Repeat("0,", 3000) + `0]}`)
		var err error
		if key == "slots" {
			_, err = ParseDefinition(raw)
		} else {
			_, _, err = BlockSample(raw, 0)
		}
		if err == nil || !strings.Contains(err.Error(), "too many") {
			t.Errorf("%s: %v", key, err)
		}
	}
}
