package quarantine

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

const issue = "https://github.com/mutex-solutions/cadenza/issues/1"

func day(s string) time.Time {
	d, err := time.Parse(dateLayout, s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestParseAndPattern(t *testing.T) {
	list := "# flaky tests\n\nTestWaitTimesOut 2026-12-01 " + issue + "\nTestBoot_Slow 2026-12-10 " + issue + "\n"
	got, err := Parse(strings.NewReader(list))
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{{"TestWaitTimesOut", day("2026-12-01"), issue}, {"TestBoot_Slow", day("2026-12-10"), issue}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Parse = %v, want %v", got, want)
	}
	p := Pattern(got)
	if p != "^(TestBoot_Slow|TestWaitTimesOut)$" {
		t.Fatalf("Pattern = %q", p)
	}
	re := regexp.MustCompile(p)
	for name, match := range map[string]bool{"TestWaitTimesOut": true, "TestWaitTimesOutLater": false, "XTestBoot_Slow": false} {
		if re.MatchString(name) != match {
			t.Errorf("pattern matches %s: %v, want %v", name, !match, match)
		}
	}
}

func TestParseRejects(t *testing.T) {
	for _, bad := range []string{
		"TestNoIssue 2026-12-01\n",
		"TestNoDate " + issue + "\n",
		"TestBadDate 2026-13-01 " + issue + "\n",
		"TestBadLink 2026-12-01 https://example.com/issues/1\n",
		"NotATest 2026-12-01 " + issue + "\n",
		"TestA 2026-12-01 " + issue + " extra\n",
		"TestA 2026-12-01 " + issue + "\nTestA 2026-12-02 " + issue + "\n",
	} {
		if _, err := Parse(strings.NewReader(bad)); err == nil {
			t.Errorf("Parse(%q): want an error", bad)
		}
	}
}

func TestExpired(t *testing.T) {
	entries := []Entry{{"TestOld", day("2026-11-01"), issue}, {"TestNew", day("2026-12-01"), issue}}
	got := Expired(entries, day("2026-12-15"), MaxAge)
	if len(got) != 1 || !strings.Contains(got[0], "TestOld has been quarantined since 2026-11-01 (over 30 days)") {
		t.Fatalf("Expired = %v", got)
	}
	if got := Expired(entries, day("2026-11-20"), MaxAge); len(got) != 0 {
		t.Fatalf("nothing is 30 days old yet: %v", got)
	}
}

func TestEmptyListHasNoPattern(t *testing.T) {
	if p := Pattern(nil); p != "" {
		t.Fatalf("Pattern(nil) = %q, want empty", p)
	}
}

// The repository's list must parse: CI reads it on every run.
func TestRepositoryListParses(t *testing.T) {
	raw, err := os.ReadFile("../../../scripts/flaky-tests.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(strings.NewReader(string(raw))); err != nil {
		t.Fatalf("scripts/flaky-tests.txt: %v", err)
	}
}
