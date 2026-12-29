package kernel

import (
	"strings"
	"testing"
)

func TestCatalogTitle(t *testing.T) {
	for in, want := range map[string]string{
		"":                                  "",
		"  Báo cáo tuần ":                   "Báo cáo tuần",
		"週報":                                "週報",
		"تقرير الأسبوع":                     "تقرير الأسبوع",
		"👩‍💻 Work":                          "👩‍💻 Work",
		strings.Repeat("ế", 80):             strings.Repeat("ế", 80),
		strings.Repeat("🇻🇳", 80):            strings.Repeat("🇻🇳", 80),
		" " + strings.Repeat("a", 80) + " ": strings.Repeat("a", 80),
	} {
		if got, ok := CatalogTitle(in); !ok || got != want {
			t.Errorf("%q gives %q, %v", in, got, ok)
		}
	}
	for _, in := range []string{strings.Repeat("ế", 81), strings.Repeat("🇻🇳", 81), "two\nlines", "a\u2028b", "a\tb", "a\x00", "left\u202Eright", "a\u200Fb", "a\u061Cb", "\u200D", "\xff"} {
		if got, ok := CatalogTitle(in); ok || got != "" {
			t.Errorf("%q is taken as %q", in, got)
		}
	}
}
