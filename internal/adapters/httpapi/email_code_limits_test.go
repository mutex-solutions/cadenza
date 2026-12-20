package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Every request for a code sets the browser's sign-in cookie again, so it
// always outlives the attempt it starts.
func TestEmailCodeRequestRefreshesTheBindingCookie(t *testing.T) {
	b := codeBrowser(t)
	first := cookieNamed(b.do(t, "POST", "/api/v1/auth/email", spec.EmailLinkInput{Email: codeOwner}, nil), "__Host-cadenza_signin")
	second := cookieNamed(b.do(t, "POST", "/api/v1/auth/email", spec.EmailLinkInput{Email: codeOwner}, nil), "__Host-cadenza_signin")
	if first == nil || second == nil || second.Value != first.Value || second.MaxAge < 15*60 {
		t.Fatalf("binding cookie: %+v then %+v", first, second)
	}
}

// The sign-in methods say the server emails codes, so an app offers the
// code step only to a server that can do it.
func TestSigninMethodsAdvertiseEmailCodes(t *testing.T) {
	b := codeBrowser(t)
	res := b.do(t, "GET", "/api/v1/auth/methods", nil, nil)
	var m spec.SigninMethods
	if err := json.NewDecoder(res.Body).Decode(&m); err != nil || !m.EmailCode || !m.EmailLink {
		t.Fatalf("methods: %+v %v", m, err)
	}
}

// The phone app's requests, which have no human check, get a smaller
// per-address limit than a browser's: the sixth in a minute is refused.
func TestAppEmailRequestsHaveAStricterLimit(t *testing.T) {
	b := codeBrowser(t)
	app := &http.Client{Transport: b.client.Transport}
	for i := range 6 {
		raw, _ := json.Marshal(spec.EmailLinkInput{Email: "someone" + string(rune('a'+i)) + "@example.com", AppKey: testAppKey})
		req, _ := http.NewRequest("POST", b.srv.URL+"/api/v1/auth/email", strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		res, err := app.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var body spec.Error
		_ = json.NewDecoder(res.Body).Decode(&body)
		res.Body.Close()
		want := http.StatusOK
		if i == 5 {
			want = http.StatusTooManyRequests
			// One answer for every limit: 429, the wait in Retry-After and
			// in the body.
			if res.Header.Get("Retry-After") != "60" || body.Error.Kind != "rate_limited" || body.Error.RetryAfter != 60 ||
				body.Error.Message != "too many attempts" || body.Error.Fix != "try again in 60 s" {
				t.Fatalf("the refusal: %s %+v", res.Header.Get("Retry-After"), body.Error)
			}
		}
		if res.StatusCode != want {
			t.Fatalf("app request %d: %d, want %d", i+1, res.StatusCode, want)
		}
	}
}
