package httpapi_test

import (
	"encoding/json"
	"net/http/cookiejar"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A browser whose answer got lost sends the same sign-in again by itself: the
// account has one more device for it, however often it does.
func TestOnePressOfSignInIsOneDevice(t *testing.T) {
	b := newBrowser(t)
	in := spec.LoginInput{Password: "correct horse battery", RetryID: "0123456789abcdef01234567"}
	for range 7 {
		// The cookie of the answer before never arrived.
		b.client.Jar, _ = cookiejar.New(nil)
		if res := b.do(t, "POST", "/api/v1/auth/login", in, nil); res.StatusCode != 200 {
			t.Fatalf("sign in: %d", res.StatusCode)
		}
	}
	var out spec.SigninDeviceList
	res := b.do(t, "GET", "/api/v1/auth/devices", nil, nil)
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || len(out.Devices) != 1 {
		t.Fatalf("%d %v: %d devices, want one", res.StatusCode, err, len(out.Devices))
	}
}
