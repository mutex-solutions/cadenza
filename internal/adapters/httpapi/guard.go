package httpapi

import (
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// checkPersonGuard enforces the two guards that name a person, after the
// credential is authenticated: GuardOwnerOnly needs a signed-in person (any
// role; the call reaches only their own account) and GuardAdmin needs the
// owner or an admin. The other guards are checked by the use cases, which
// know the artifact or file the call names.
func checkPersonGuard(g spec.Guard, p *accessdomain.Principal) error {
	switch g {
	case spec.GuardOwnerOnly:
		if p == nil || !p.Person() {
			return kernel.Forbidden("only a signed-in person can do this").WithFix("sign in on the web or the app")
		}
	case spec.GuardAdmin:
		if p == nil || !p.Admin() {
			return kernel.Forbidden("only admins can do this").WithFix("ask the server's owner or an admin")
		}
	}
	return nil
}
