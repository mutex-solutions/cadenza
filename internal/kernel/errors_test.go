package kernel

import (
	"errors"
	"fmt"
	"testing"
)

func TestTheLogHasItsOwnTextForAnError(t *testing.T) {
	plain := Invalid("the title is empty").WithFix("write one")
	named := NotFound("made-up.pdf is gone").WithFix("add made-up.pdf again").ForLog("a file is gone")
	named.Err = errors.New("made-up cause")
	for want, err := range map[string]error{
		"the title is empty (fix: write one)":                 plain,
		"a file is gone":                                      named,
		"copying: a file is gone":                             fmt.Errorf("copying: %w", named),
		"a file is gone\nthe title is empty (fix: write one)": errors.Join(named, plain),
		"storing: a file is gone":                             Internal(named, "storing"),
	} {
		if got := LogText(err); got != want {
			t.Errorf("the log says %q, want %q", got, want)
		}
	}
	if want := "made-up.pdf is gone (fix: add made-up.pdf again): made-up cause"; named.Error() != want {
		t.Errorf("the error itself says %q, want %q", named, want)
	}
}
