package specmap

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// Settings can offer Connect only if the company account leaves the server
// with the passkeys.
func TestPasskeyListCarriesTheCompanyAccount(t *testing.T) {
	got := PasskeyListToSpec(access.PasskeyList{SSO: &access.CompanyAccount{Name: "Acme SSO", Connected: true}})
	if got.SSO == nil || *got.SSO != (spec.CompanyAccount{Name: "Acme SSO", Connected: true}) {
		t.Fatalf("the company account = %+v", got.SSO)
	}
	if got := PasskeyListToSpec(access.PasskeyList{}); got.SSO != nil {
		t.Fatalf("company sign-in is off: %+v", got.SSO)
	}
}
