package mcptools

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// An artifact found by its title has the id a server gave: the next step
// repeats it only when it is one word, as the agent puts it into a command.
func TestOpenNamesOnlyAnIDThatIsOneWord(t *testing.T) {
	for id, named := range map[string]bool{"t_1": true, "t_1; b": false, "t_$(draft)": false, "--help": false, "t_1\nb": false} {
		for _, in := range []struct {
			editNow string
			edit    bool
		}{{spec.OpenEditable, true}, {"", true}, {"", false}} {
			f := &fakeOpener{list: []spec.ArtifactEntry{{ID: id, Title: "Plan"}}, readable: map[string]bool{id: in.editNow != ""}, editNow: in.editNow}
			got, err := OpenFor(context.Background(), f, Ask{Ref: "Plan", Edit: in.edit})
			if err != nil || got.Next == "" {
				t.Fatalf("%q: %+v %v", id, got, err)
			}
			if strings.Contains(got.Next, id) != named {
				t.Errorf("%q, %+v: next is %q", id, in, got.Next)
			}
		}
	}
}
