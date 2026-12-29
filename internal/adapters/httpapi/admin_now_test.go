package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// lateGate lets everybody in as an admin, as sign-in does for an account that
// stops being one right after it was read.
type lateGate struct{ *account.Service }

func (lateGate) Suspended(kernel.OwnerID) bool { return false }

func (g lateGate) Me(ctx context.Context, id kernel.OwnerID) (account.Me, error) {
	me, err := g.Service.Me(ctx, id)
	me.Role = account.RoleAdmin
	return me, err
}

// adminCalls calls every admin route with an empty body and hands each answer
// to check.
func (h *harness) adminCalls(t *testing.T, token string, check func(e spec.Endpoint, code int, got spec.ErrorBody)) {
	t.Helper()
	n := 0
	for _, e := range spec.Endpoints {
		if e.Guard != spec.GuardAdmin {
			continue
		}
		n++
		var body any
		if e.Input != nil {
			body = map[string]any{}
		}
		code, got := h.call(t, e.Method, strings.NewReplacer("{id}", "x").Replace(e.Path), token, body, nil)
		check(e, code, got)
	}
	if n < len(serverWide) {
		t.Errorf("only %d admin routes, want at least %d", n, len(serverWide))
	}
}

// endings are the ways to stop being an admin, each with its way back.
var endings = map[string]struct {
	end, back func(ctx context.Context, r account.Repo, id kernel.OwnerID) (bool, error)
}{
	"now a member": {
		func(ctx context.Context, r account.Repo, id kernel.OwnerID) (bool, error) {
			return r.SetRole(ctx, id, account.RoleMember)
		},
		func(ctx context.Context, r account.Repo, id kernel.OwnerID) (bool, error) {
			return r.SetRole(ctx, id, account.RoleAdmin)
		},
	},
	"suspended": {
		func(ctx context.Context, r account.Repo, id kernel.OwnerID) (bool, error) {
			return r.SetSuspended(ctx, id, &testkit.Start)
		},
		func(ctx context.Context, r account.Repo, id kernel.OwnerID) (bool, error) {
			return r.SetSuspended(ctx, id, nil)
		},
	},
}

// A request that came in while its sender was still an admin reads nothing
// once they no longer are, not even which error it would have got, and no
// change of theirs is made.
func TestEveryAdminRouteRefusesAFormerAdmin(t *testing.T) {
	for name, way := range endings {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.Public(t)
			admin, token := h.Member(t, "ada@example.com", account.RoleAdmin)
			if ok, err := way.end(t.Context(), h.Store.Account(), admin); err != nil || !ok {
				t.Fatalf("%v %v", ok, err)
			}
			h.Access.UseGate(lateGate{h.Accounts})
			h.adminCalls(t, token, func(e spec.Endpoint, code int, got spec.ErrorBody) {
				if e.Method == http.MethodGet && code != http.StatusForbidden || code < 400 || code >= 500 {
					t.Errorf("%s by a former admin: %d %+v, want 403 for a read and no change made", e.Name, code, got)
				}
			})
		})
	}
}

// answering runs then right before an answer goes out: at its handler's
// at-th and last look at the header.
type answering struct {
	*httptest.ResponseRecorder
	headers, sent, at int
	then              func()
}

func (w *answering) Header() http.Header {
	if w.headers++; w.headers == w.at {
		w.then()
	}
	return w.ResponseRecorder.Header()
}

func (w *answering) WriteHeader(status int) {
	if w.sent == 0 {
		w.sent = w.headers
	}
	w.ResponseRecorder.WriteHeader(status)
}

// Who stops being an admin after everything was read, right before the answer
// goes out, gets none of it. A change was made by then, and says so.
func TestAdminReadsLookAtTheAccountLast(t *testing.T) {
	for name, way := range endings {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.Public(t)
			admin, token := h.Member(t, "ada@example.com", account.RoleAdmin)
			other, _ := h.Member(t, "bo@example.com", account.RoleMember)
			page := &legal.Report{ID: kernel.NewID("rp"), Reason: legal.ReasonOther, Path: "/s/x", Name: "Ana", Email: "ana@example.com",
				Details: "d", Status: legal.ReportReceived, CreatedAt: testkit.Start}
			must(t, h.Store.Legal().CreateReport(t.Context(), page))
			person, err := h.Accounts.FileReport(t.Context(), account.NewReport{Kind: account.ReportAccount, AccountID: other, Title: "Bo", Reason: "spam"})
			must(t, err)
			ids := map[string]string{"report-view": page.ID, "account-report": person}
			change := func(f func(context.Context, account.Repo, kernel.OwnerID) (bool, error)) {
				if ok, err := f(t.Context(), h.Store.Account(), admin); err != nil || !ok {
					t.Fatalf("%v %v", ok, err)
				}
			}
			for _, e := range spec.Endpoints {
				if e.Guard != spec.GuardAdmin {
					continue
				}
				call := func(at int) *answering {
					id := ids[e.Name]
					if id == "" {
						id = "x"
					}
					r := httptest.NewRequest(e.Method, strings.NewReplacer("{id}", id).Replace(e.Path), strings.NewReader("{}"))
					r.Header.Set("Content-Type", "application/json")
					r.Header.Set("Authorization", "Bearer "+token)
					w := &answering{ResponseRecorder: httptest.NewRecorder(), at: at, then: func() { change(way.end) }}
					h.API.ServeHTTP(w, r)
					return w
				}
				before := call(0)
				after := call(before.sent)
				if after.headers < after.at {
					t.Fatalf("%s: the role was not taken away", e.Name)
				}
				change(way.back)
				if e.Method != http.MethodGet {
					if after.Code != before.Code {
						t.Errorf("%s, a change: %d, want %d as for an admin", e.Name, after.Code, before.Code)
					}
					continue
				}
				var refused spec.Error
				if err := json.Unmarshal(after.Body.Bytes(), &refused); err != nil || before.Code != http.StatusOK || after.Code != http.StatusForbidden || refused.Error.Kind != string(kernel.KindForbidden) {
					t.Errorf("%s: %d for an admin, then %d %s; want 200, then only a 403", e.Name, before.Code, after.Code, after.Body)
				}
			}
		})
	}
}

// The same calls get past the check for who is an admin: one of a Public
// server, and the owner of a Local one.
func TestEveryAdminRouteLetsAnAdminIn(t *testing.T) {
	for name, signIn := range map[string]func(t *testing.T, h *harness) string{
		"an admin": func(t *testing.T, h *harness) string {
			h.Public(t)
			_, token := h.Member(t, "ada@example.com", account.RoleAdmin)
			return token
		},
		"the owner of a Local server": func(t *testing.T, h *harness) string {
			_, token := h.Owner(t)
			return token
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.adminCalls(t, signIn(t, h), func(e spec.Endpoint, code int, got spec.ErrorBody) {
				if code == http.StatusForbidden || code == http.StatusUnauthorized || code >= 500 {
					t.Errorf("%s: %d %+v", e.Name, code, got)
				}
			})
		})
	}
}
