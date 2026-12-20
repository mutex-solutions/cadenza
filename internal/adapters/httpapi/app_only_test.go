package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A browser can't take the phone app's way past the human check: a request
// for the app's code, or its token exchange, that carries a browser's
// Origin or Sec-Fetch-Mode is refused, and sets no cookie.
func TestBrowserCantUseTheAppsCodePath(t *testing.T) {
	h, _, human := humanHarness(t)
	for _, header := range []string{"Origin", "Sec-Fetch-Mode"} {
		for path, body := range map[string]any{
			"/api/v1/auth/email":     spec.EmailLinkInput{Email: codeOwner, AppKey: testAppKey},
			"/api/v1/auth/app/token": spec.AppTokenInput{Grant: spec.GrantEmailCode, Attempt: "a", Code: "123456", AppKey: testAppKey},
		} {
			raw, _ := json.Marshal(body)
			req, _ := http.NewRequest("POST", h.srv.URL+path, bytes.NewReader(raw))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set(header, map[string]string{"Origin": h.srv.URL, "Sec-Fetch-Mode": "cors"}[header])
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != http.StatusForbidden || len(res.Cookies()) != 0 {
				t.Fatalf("%s with %s: %d, cookies %v", path, header, res.StatusCode, res.Cookies())
			}
		}
	}
	if len(human.actions) != 0 || len(h.SigninMail.Sent()) != 0 {
		t.Fatalf("a refused app request reached the check or sent mail: %v", human.actions)
	}
}
