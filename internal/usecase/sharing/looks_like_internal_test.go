package sharing

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
)

func TestAPersonLooksLikeAContactInLettersOfAnotherWidthOrStyle(t *testing.T) {
	mai := sharingdomain.Profile{Owner: "mai", Handle: "mai.tran", Name: "Mai Tran"}
	for _, name := range []string{"Ｍａｉ Ｔｒａｎ", "𝐌𝐚𝐢 𝐓𝐫𝐚𝐧"} {
		eve := sharingdomain.Profile{Owner: "eve", Handle: "x1", Name: name}
		if got := personView(eve, "here", []sharingdomain.Profile{mai}); got.LooksLike != "mai.tran" || got.Name != name {
			t.Errorf("%q beside a contact's Mai Tran: %+v", name, got)
		}
		if got := personView(mai, "here", []sharingdomain.Profile{eve}); got.LooksLike != "x1" {
			t.Errorf("Mai Tran beside a contact's %q: %+v", name, got)
		}
	}
}
