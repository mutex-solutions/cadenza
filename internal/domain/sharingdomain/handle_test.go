package sharingdomain

import (
	"testing"
)

func TestHandleRules(t *testing.T) {
	for h, ok := range map[string]bool{"mai": true, "mai.tran": true, "m4i_t-n": true, "m": false, "Mai": false, ".mai": false,
		"mai tran": false, "mai@x": false, "maï": false, "abcdefghijklmnopqrstuvwxyz0123456": false} {
		if err := CheckHandle(h); (err == nil) != ok {
			t.Errorf("%q: %v, want ok=%v", h, err, ok)
		}
	}
}

func TestLooksLikeFlagsConfusableNames(t *testing.T) {
	contacts := []Profile{{Owner: "mai", Handle: "mai.tran", Name: "Mai Tran"}}
	for _, p := range []Profile{{Owner: "eve", Handle: "mai-tran"}, {Owner: "eve", Handle: "rnai.tran"}, {Owner: "eve", Handle: "x", Name: "Mai  Tran"},
		{Owner: "eve", Handle: "mal.tran"}} {
		if LooksLike(p, contacts) != "mai.tran" {
			t.Errorf("%+v should look like mai.tran", p)
		}
	}
	if got := LooksLike(Profile{Owner: "mai", Handle: "mai.tran"}, contacts); got != "" {
		t.Errorf("the contact itself is flagged: %q", got)
	}
	if got := LooksLike(Profile{Owner: "bao", Handle: "bao"}, contacts); got != "" {
		t.Errorf("an unlike name is flagged: %q", got)
	}
}
