package e2e

import (
	"net/http"
	"testing"
)

// A page address with bytes no database holds as text (NUL, invalid UTF-8)
// names no page: it answers "not found" on every database, as the API does
// for its ids, never a server error.
func TestPageAddressNoDatabaseHoldsIsNotFound(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		for _, path := range []string{"/s/nothing", "/s/a%00", "/s/%FF", "/s/a%00/files/" + "0000000000000000000000000000000000000000000000000000000000000000"} {
			req, _ := http.NewRequest("GET", s.url+path, nil)
			req.AddCookie(&http.Cookie{Name: "cadenza_session", Value: s.owner, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != http.StatusNotFound {
				t.Errorf("GET %s: %d, want 404", path, res.StatusCode)
			}
		}
	})
}
