package httpapi

import (
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Resolve checks each admitted session and its person before the handler runs.
func checkEndpointGuard(e spec.Endpoint, p *accessdomain.Principal) error {
	if e.Guard == spec.GuardShared && p != nil && p.Role == accessdomain.RoleSession && p.SessionID != "" {
		switch e.Name {
		case "member-file", "shared-comment", "shared-note-save":
			return nil
		}
	}
	return checkPersonGuard(e.Guard, p)
}

// checkPersonGuard enforces the two guards that name a person, after the
// credential is authenticated: GuardOwnerOnly needs a signed-in person (any
// role; the call reaches only their own account), as GuardShared does (the
// handler takes a library.Reach, see sharedRoute), and GuardAdmin needs the
// owner or an admin. The other guards are checked by the use cases, which
// know the artifact or file the call names.
func checkPersonGuard(g spec.Guard, p *accessdomain.Principal) error {
	switch g {
	case spec.GuardOwnerOnly, spec.GuardShared:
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
