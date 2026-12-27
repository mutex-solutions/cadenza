package template

import (
	"fmt"
	"strings"
	"testing"
)

func TestBlockSampleExplainsValue(t *testing.T) {
	for _, tc := range []struct{ kind, extra, value, want string }{
		{"date", "", `"wrong"`, "YYYY-MM-DD"},
		{"link", "", `"wrong"`, "https"},
		{"choice", `,"choices":["yes","no"]`, `"wrong"`, "choice"},
		{"number", "", `"two"`, "number"},
		{"picture", "", `"wrong"`, "image"},
		{"list", `,"fields":[{"name":"item","type":"text"}]`, `"wrong"`, "list"},
		{"text", `,"required":true`, `""`, "required"},
		{"text", "", `[]`, "list"},
		{"text", "", `42`, "text"},
	} {
		_, err := ParseBlock([]byte(fmt.Sprintf(`{"name":"my-card","fields":[{"name":"day","type":"%s"%s}],"html":"Card","sample":{"day":%s}}`, tc.kind, tc.extra, tc.value)))
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "day") {
			t.Errorf("%s %s: %v", tc.kind, tc.value, err)
		}
	}
}
