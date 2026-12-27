package webpush

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/safedial"
)

// countingTransport records that a request was made and answers 201.
type countingTransport struct{ n atomic.Int32 }

func (c *countingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.n.Add(1)
	return &http.Response{StatusCode: http.StatusCreated, Body: http.NoBody, Header: http.Header{}}, nil
}

func defaultSender(t *testing.T, provider string, client *http.Client) *Sender {
	t.Helper()
	pub, priv, err := GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{VAPIDPublicKey: pub, VAPIDPrivateKey: priv, Subscriber: "mailto:ops@example.com", Provider: provider,
		HTTPClient: client})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// A "webpush" subscription may only name a browser's push service: a
// metadata address, an internal host or a look-alike name is refused before
// any request is made.
func TestWebPushOnlyPostsToKnownServices(t *testing.T) {
	rt := &countingTransport{}
	s := defaultSender(t, Provider, &http.Client{Transport: rt})
	for _, endpoint := range []string{
		"https://169.254.169.254/latest/meta-data",
		"https://127.0.0.1:8080/v1/admin",
		"https://intranet.local/x",
		"https://fcm.googleapis.com.evil.example/x",
		"https://evilfcm.googleapis.com.example/x",
	} {
		_, err := s.Send(context.Background(), subscription(t, endpoint), msg)
		if !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: err = %v, want invalid", endpoint, err)
		}
	}
	if n := rt.n.Load(); n != 0 {
		t.Fatalf("%d requests went out", n)
	}
	for _, endpoint := range []string{
		"https://fcm.googleapis.com/fcm/send/abc",
		"https://updates.push.services.mozilla.com/wpush/v2/abc",
		"https://web.push.apple.com/abc",
		"https://wns2-par02p.notify.windows.com/w/?token=abc",
	} {
		if _, err := s.Send(context.Background(), subscription(t, endpoint), msg); err != nil {
			t.Errorf("%s: %v", endpoint, err)
		}
	}
	if n := rt.n.Load(); n != 4 {
		t.Fatalf("%d requests to known services, want 4", n)
	}
}

// UnifiedPush distributors live anywhere, so their host is not checked, but
// the default client refuses to connect to anything that is not public. The
// check runs at dial time on the resolved address, so a name that resolves
// to a private address ("localhost" here; a rebinding name in an attack) is
// refused too.
func TestUnifiedPushRefusesPrivateAddressesAtDial(t *testing.T) {
	var c captured
	ts := pushServer(t, http.StatusCreated, &c)
	u, _ := url.Parse(ts.URL)
	s := defaultSender(t, ProviderUnifiedPush, nil)
	for _, endpoint := range []string{ts.URL + "/up", "https://localhost:" + u.Port() + "/up"} {
		_, err := s.Send(context.Background(), subscription(t, endpoint), msg)
		if !kernel.Is(err, kernel.KindUnavailable) || !errors.Is(err, safedial.ErrNotPublic) {
			t.Errorf("%s: err = %v, want refused as not public", endpoint, err)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.body != nil {
		t.Fatal("the private server was reached")
	}
}

func TestEveryBrowsersOwnServiceIsAllowed(t *testing.T) {
	s := defaultSender(t, Provider, nil)
	for _, endpoint := range []string{
		"https://fcm.googleapis.com/fcm/send/x", "https://jmt17.google.com/fcm/send/x", "https://updates.push.services.mozilla.com/wpush/v2/x",
		"https://web.push.apple.com/x", "https://wns2-par02p.notify.windows.com/w/?token=x",
	} {
		if _, err := s.parseToken(subscription(t, endpoint)); err != nil {
			t.Errorf("%s: %v", endpoint, err)
		}
	}
	// Chromium names one host of google.com, so nothing beside or below it is one.
	for _, endpoint := range []string{"https://google.com/x", "https://jmt18.google.com/x", "https://x.jmt17.google.com/x", "https://jmt17.google.com.evil.test/x"} {
		if _, err := s.parseToken(subscription(t, endpoint)); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: err = %v, want refused", endpoint, err)
		}
	}
}

func TestKnownService(t *testing.T) {
	if !knownService("FCM.googleapis.com.", DefaultServices) || knownService("googleapis.com", DefaultServices) ||
		knownService("push.apple.com.evil", DefaultServices) {
		t.Fatal("knownService matches wrongly")
	}
}
