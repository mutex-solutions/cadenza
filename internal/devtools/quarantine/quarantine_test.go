package quarantine

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const issue = "https://github.com/mutex-solutions/cadenza/issues/1"

func TestParseAndPattern(t *testing.T) {
	list := "# flaky tests\n\nTestWaitTimesOut " + issue + "\nTestBoot_Slow " + issue + "\n"
	got, err := Parse(strings.NewReader(list))
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{{"TestWaitTimesOut", issue}, {"TestBoot_Slow", issue}}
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
		"TestNoIssue\n",
		"TestBadLink https://example.com/issues/1\n",
		"NotATest " + issue + "\n",
		"TestA " + issue + " extra\n",
		"TestA " + issue + "\nTestA " + issue + "\n",
	} {
		if _, err := Parse(strings.NewReader(bad)); err == nil {
			t.Errorf("Parse(%q): want an error", bad)
		}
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
