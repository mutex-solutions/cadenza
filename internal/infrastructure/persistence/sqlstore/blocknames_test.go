package sqlstore

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestAttachmentNames(t *testing.T) {
	cases := []struct {
		name string
		in   library.Attachment
		want string
	}{
		{"template keys in order", library.Attachment{Template: "bug-fix", Data: json.RawMessage(`{"root_cause":{"a":1},"fix":[1,{"x":2}]}`)},
			"bug-fix root_cause fix"},
		{"a file", library.Attachment{File: &media.FileRef{Name: "shot.png"}}, "shot.png"},
		{"data not an object", library.Attachment{Template: "plan", Data: json.RawMessage(`[1,2]`)}, "plan"},
		{"data not JSON", library.Attachment{Template: "plan", Data: json.RawMessage(`not json`)}, "plan"},
		{"cut-off data keeps the keys read", library.Attachment{Template: "plan", Data: json.RawMessage(`{"a":1,"b":`)}, "plan a b"},
		{"nothing", library.Attachment{}, ""},
	}
	for _, c := range cases {
		if got := AttachmentNames(c.in); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestMergeBlockNames(t *testing.T) {
	cases := []struct {
		current string
		sets    []string
		want    string
		changed bool
	}{
		{"", []string{"bug-fix root_cause"}, "bug-fix root_cause", true},
		{"bug-fix root_cause", []string{"bug-fix root_cause", ""}, "bug-fix root_cause", false},
		{"bug-fix root_cause", []string{"bug-fix", "shot.png"}, "bug-fix root_cause shot.png", true},
		{"plan", []string{"plan steps"}, "plan plan steps", true},
		{"a", []string{"b", "b"}, "a b", true},
		{"bigplan", []string{"plan"}, "bigplan plan", true}, // whole sets only, not parts of words
	}
	for _, c := range cases {
		got, changed := MergeBlockNames(c.current, c.sets)
		if got != c.want || changed != c.changed {
			t.Errorf("MergeBlockNames(%q, %q) = %q, %v; want %q, %v", c.current, c.sets, got, changed, c.want, c.changed)
		}
	}
	full := strings.Repeat("x", MaxBlockNames-2)
	if got, changed := MergeBlockNames(full, []string{"toolong", "y"}); changed || got != full {
		t.Errorf("past the cap nothing is added: %d chars, changed %v", len(got), changed)
	}
}
