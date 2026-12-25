package sqlstore

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// Every way a hash can stand in stored text is found, in lowercase.
func TestEachSpelledHash(t *testing.T) {
	sha := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	escaped := ""
	for i := range len(sha) {
		escaped += `\u00` + "0123456789abcdef"[sha[i]>>4:][:1] + "0123456789abcdef"[sha[i]&15:][:1]
	}
	// A letter, for the escape of a digit ends in that digit: \u0030 is 0.
	before, after, _ := strings.Cut(sha, "a")
	nested := func(times int) string {
		s := before + `\u0061` + after
		for range times {
			s = strings.Replace(s, `\`, `\u005c`, 1)
		}
		return s
	}
	for name, text := range map[string]string{
		"escaped again 7 times":         nested(7),
		"escaped again 5000 times":      nested(5000),
		"the u escaped":                 before + `\\\u00750061` + after,
		"a digit of the escape escaped": before + `\u00\u00361` + after,
		"plain":                         `{"sha256":"` + sha + `"}`,
		"capitals":                      strings.ToUpper(sha),
		"mixed case":                    strings.ToUpper(sha[:9]) + sha[9:],
		"in a link":                     "https://x.example/blob/" + sha + "?sig=1",
		"inside a longer run":           "ff" + sha + "00",
		"one letter escaped":            before + `\u0061` + after,
		"every digit escaped":           escaped,
		"escaped, capital hex":          `\u0030` + sha[1:31] + `\u0046` + sha[32:],
		"quoted twice":                  strings.ReplaceAll(escaped, `\`, `\\`),
		"quoted three times":            strings.ReplaceAll(escaped, `\`, `\\\\`),
		"not JSON":                      `{"x": ` + sha + `}}}`,
		"escape at the end":             sha[:63] + `\u0066`,
		"after an odd backlash":         `\` + sha,
	} {
		var got []string
		eachSpelledHash(text, func(s string) { got = append(got, s) })
		if !slices.Contains(got, sha) {
			t.Errorf("%s: %q gave %v", name, text, got)
		}
	}
	for name, text := range map[string]string{
		"63 digits":       sha[1:],
		"a gap":           sha[:32] + " " + sha[32:],
		"another letter":  sha[:10] + "g" + sha[11:],
		"a short escape":  `\u00`,
		"nothing":         "",
		"escaped non-hex": `\u00zz` + sha[2:],
	} {
		eachSpelledHash(text, func(s string) {
			if s == sha {
				t.Errorf("%s: %q read as the hash", name, text)
			}
		})
	}
}

// Only the file bookkeeping and reports are left unread, so a new table is read by itself.
func TestFileBookkeepingTables(t *testing.T) {
	want := []string{"account_reports", "file_uploads", "files", "pending_file_deletions", "reports", "schema_migrations", "upload_grants"}
	got := slices.Sorted(maps.Keys(fileBookkeeping))
	got = slices.Sorted(slices.Values(slices.AppendSeq(got, maps.Keys(reportTables))))
	if !slices.Equal(got, want) {
		t.Fatalf("tables left unread: %v, want %v; a table left out can hide a use", got, want)
	}
}
