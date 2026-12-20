package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Every path id and query value is checked in one place: text a database
// can't hold (invalid UTF-8, NUL) or an over-long id is invalid, for every
// endpoint, before any store sees it (Postgres answered such ids with a
// server error).
func TestParamsAreCheckedEverywhere(t *testing.T) {
	h, owner, _, made := libraryHarness(t)
	long := strings.Repeat("t", kernel.MaxIDBytes+1)
	for _, c := range [][2]string{
		{"GET", "/api/v1/threads/%FF"},
		{"GET", "/api/v1/threads/t%00"},
		{"GET", "/api/v1/threads/" + long},
		{"POST", "/api/v1/threads/%FE/read"},
		{"POST", "/api/v1/artifacts/%FF/star"},
		{"DELETE", "/api/v1/artifacts/a%00/star"},
		{"GET", "/api/v1/templates/%FF"},
		{"GET", "/api/v1/library?machine=%FF"},
		{"GET", "/api/v1/library?session=s%00"},
		{"GET", "/api/v1/threads?archived=%FF"},
		{"GET", "/api/v1/events?after=%00"},
		{"GET", "/api/v1/library?q=" + strings.Repeat("a", kernel.MaxParamBytes+1)},
	} {
		if code, e := h.call(t, c[0], c[1], owner, nil, nil); code != http.StatusBadRequest || e.Kind != "invalid" {
			t.Errorf("%s %s: %d %+v", c[0], c[1], code, e)
		}
	}
	if code, _ := h.call(t, "GET", "/api/v1/threads/"+made[0], owner, nil, nil); code != http.StatusOK {
		t.Errorf("a good id: %d", code)
	}
}

// A NUL character anywhere in a JSON body is invalid (S-3: Postgres answered
// a NUL in a title, note or question with a server error).
func TestBodiesWithNULAreInvalid(t *testing.T) {
	h, owner, _, _ := libraryHarness(t)
	for _, c := range []struct{ method, path, body string }{
		{"POST", "/api/v1/drafts", `{"title":"a\u0000b"}`},
		{"POST", "/api/v1/auth/email", `{"email":"a@b.c\u0000"}`},
	} {
		req, _ := http.NewRequest(c.method, h.srv.URL+c.path, strings.NewReader(c.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+owner)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusBadRequest {
			t.Errorf("%s %s: %d", c.method, c.path, res.StatusCode)
		}
	}
}
