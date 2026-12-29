package httpapi

import (
	"context"
	"maps"
	"net/http"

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

// adminRead is h for an admin's read, answered only to who is an admin when
// the answer goes out: they may have stopped being one since the request came
// in, also while h was reading. This is the one look for all of these routes,
// so what h calls needs none of its own unless it changes something. An
// admin's change is not looked at here: its use case does so together with
// the change, and once that is made its answer is true.
func (a *API) adminRead(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
		header := w.Header().Clone()
		first := &lookFirst{ResponseWriter: w, r: r, check: a.d.Accounts.CheckAdmin, reader: p.Owner}
		err := h(first, r, p)
		if refused := first.look(r.Context()); refused != nil { // h answered nothing, or only an error
			clear(w.Header())
			maps.Copy(w.Header(), header)
			return refused
		}
		return err
	}
}

// lookFirst looks right before the first byte of an answer and lets nothing
// out when that refuses. An answer sent in parts is looked at once, before its
// first part. It has no Flush or Unwrap, which would go around the look.
type lookFirst struct {
	http.ResponseWriter
	r       *http.Request
	check   func(ctx context.Context, id kernel.OwnerID) error
	reader  kernel.OwnerID
	looked  bool
	refused error
}

// look asks once, and from then on says what it was told.
func (w *lookFirst) look(ctx context.Context) error {
	if !w.looked {
		w.looked, w.refused = true, w.check(ctx, w.reader)
	}
	return w.refused
}

func (w *lookFirst) WriteHeader(status int) {
	if w.look(w.r.Context()) == nil {
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *lookFirst) Write(b []byte) (int, error) {
	if err := w.look(w.r.Context()); err != nil {
		return 0, err
	}
	return w.ResponseWriter.Write(b)
}
