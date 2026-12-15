package httpapi_test

import (
	"bytes"
	"net/http"
	"testing"
)

func TestSetupFromBehindAProxyNeedsTheToken(t *testing.T) {
	h := newHarness(t)
	setup := func(token string) int {
		body := `{"password":"correct horse battery","setup_token":"` + token + `"}`
		req, _ := http.NewRequest("POST", h.srv.URL+"/v1/auth/setup", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", "203.0.113.9")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if code := setup(""); code != http.StatusForbidden {
		t.Fatalf("a forwarded caller without the token claims the server: %d", code)
	}
	if code := setup(h.Access.NewSetupToken()); code != http.StatusOK {
		t.Fatalf("with the token from the log, setup works: %d", code)
	}
}
