package account

import (
	"strings"
	"testing"
)

func TestCountImportColumns(t *testing.T) {
	for _, tc := range []struct {
		table, col, prefix, suffix, entry string
		n                                 int
	}{
		{"attachments", "view", `{"slots":[`, `]}`, `{}`, 2000},
		{"templates", "definition", `{"slots":[`, `]}`, `0`, 3000},
		{"blocks", "definition", `{"fields":[`, `]}`, `0`, 3000},
		{"attachments", "view", `{"pages":[{"slots":[`, `]}]}`, `"a"`, 2000},
		{"blocks", "definition", `{"fields":[{"fields":[`, `]}]}`, `{}`, 2000},
		{"replies", "artifacts", `[`, `]`, `""`, 12},
	} {
		t.Run(tc.table, func(t *testing.T) {
			rows := []Row{{tc.col: tc.prefix + strings.Repeat(tc.entry+",", tc.n-1) + tc.entry + tc.suffix}}
			if err := checkLists(tc.table, rows); err == nil {
				t.Error("column not counted")
			}
		})
	}
}
