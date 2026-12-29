package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// An answer sent in parts is looked at right before its first part: then
// nothing of it goes out, its headers neither. What began goes on to its end.
func TestAnAdminsReadInPartsIsLookedAtBeforeTheFirst(t *testing.T) {
	for name, c := range map[string]struct {
		endBefore int
		want      string
	}{"before the first part": {0, ""}, "between the parts": {1, "part part "}} {
		t.Run(name, func(t *testing.T) {
			e := testkit.New(t)
			e.Public(t)
			admin, _ := e.Member(t, "ada@example.com", account.RoleAdmin)
			a := &API{d: Deps{Accounts: e.Accounts}}
			w := httptest.NewRecorder()
			w.Header().Set("Cache-Control", "no-store")
			err := a.adminRead(func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
				w.Header().Set("Content-Disposition", "attachment")
				for i := range 2 {
					if i == c.endBefore {
						if ok, err := e.Store.Account().SetRole(r.Context(), admin, account.RoleMember); err != nil || !ok {
							t.Fatalf("%v %v", ok, err)
						}
					}
					_, _ = w.Write([]byte("part ")) // as a handler that goes on whatever happens
				}
				return nil
			})(w, httptest.NewRequest(http.MethodGet, "/", nil), &accessdomain.Principal{Owner: admin})
			if refused := kernel.Is(err, kernel.KindForbidden); refused != (c.want == "") || w.Body.String() != c.want {
				t.Errorf("%v, sent %q; want %q", err, w.Body, c.want)
			}
			if got := w.Header().Get("Content-Disposition"); (got == "") != (c.want == "") || w.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("headers %v", w.Header())
			}
		})
	}
}
