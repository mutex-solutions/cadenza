package publicpage

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	iosPhoneUA = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1"
	pixelUA    = "Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 Chrome/140.0 Mobile Safari/537.36"
	macUA      = "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/605.1.15 Safari/605.1.15"
)

var stores = GetApp{IOS: "https://testflight.apple.com/join/abc", Android: "https://play.google.com/store/apps/details?id=solutions.mutex.cadenza"}

func phoneRequest(target, ua string) *http.Request {
	r := httptest.NewRequest("GET", target, nil)
	r.Header.Set("User-Agent", ua)
	return r
}

// A phone's browser gets Open in Cadenza with the page's full address, and
// its own store's link; a computer's gets neither.
func TestAppBar(t *testing.T) {
	p := &Pages{d: Deps{PublicURL: "https://cadenza.example.com/", GetApp: stores}}
	cases := []struct {
		ua, get string
	}{{iosPhoneUA, stores.IOS}, {pixelUA, stores.Android}}
	for _, c := range cases {
		b := p.appBar(phoneRequest("http://internal:8080/p/abc", c.ua))
		if b == nil || string(b.Open) != "cadenza://open?url=https%3A%2F%2Fcadenza.example.com%2Fp%2Fabc" || b.Get != c.get {
			t.Errorf("%s: %+v", c.ua, b)
		}
	}
	if b := p.appBar(phoneRequest("https://cadenza.example.com/p/abc", macUA)); b != nil {
		t.Errorf("a computer got %+v", b)
	}
}

// Without a public address the page names itself as the browser asked for
// it; a store link that isn't https is left out rather than linked.
func TestAppBarFallbacks(t *testing.T) {
	p := &Pages{d: Deps{GetApp: GetApp{IOS: "javascript:alert(1)"}}}
	b := p.appBar(phoneRequest("https://lan.example:8790/s/xyz", iosPhoneUA))
	if b == nil || string(b.Open) != "cadenza://open?url=https%3A%2F%2Flan.example%3A8790%2Fs%2Fxyz" || b.Get != "" {
		t.Fatalf("bar %+v", b)
	}
	if b := p.appBar(phoneRequest("http://192.168.1.5:8790/p/abc", pixelUA)); b == nil ||
		string(b.Open) != "cadenza://open?url=http%3A%2F%2F192.168.1.5%3A8790%2Fp%2Fabc" || b.Get != "" {
		t.Fatalf("over http %+v", b)
	}
}

// The /s/ page shows the bar on a phone, even before sign-in, where the
// app (already signed in) is the easier way in; the page varies by browser.
func TestPagesShowOpenInCadenzaOnPhones(t *testing.T) {
	rp := newRequestPage(t)
	pages := New(Deps{Sharing: rp.Sharing, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Cookie: "cadenza_session", GetApp: stores})
	open := func(ua string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		pages.ServeHTTP(w, phoneRequest("https://cadenza.test/s/"+rp.slug, ua))
		return w
	}
	w := open(iosPhoneUA)
	body := w.Body.String()
	if w.Code != http.StatusUnauthorized || w.Header().Get("Vary") != "User-Agent" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	for _, want := range []string{
		`<aside class="app"><span>Have the Cadenza app?</span> <a class="open" href="cadenza://open?url=https%3A%2F%2Fcadenza.test%2Fs%2F` + rp.slug + `">Open in Cadenza</a>`,
		`<a class="get" href="https://testflight.apple.com/join/abc" rel="noopener">Get the app</a>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q:\n%s", want, body)
		}
	}
	if body := open(macUA).Body.String(); strings.Contains(body, "Open in Cadenza") {
		t.Errorf("a computer's page has the bar:\n%s", body)
	}
}
