package safedial

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestPublicAddr(t *testing.T) {
	cases := map[string]bool{
		"8.8.8.8": true, "1.1.1.1": true, "2606:4700:4700::1111": true, "142.250.4.95": true,
		"127.0.0.1": false, "10.1.2.3": false, "172.16.0.1": false, "192.168.1.1": false, "169.254.169.254": false,
		"100.64.0.1": false, "0.0.0.0": false, "224.0.0.1": false, "255.255.255.255": false, "198.18.0.1": false,
		"::1": false, "::": false, "fe80::1": false, "fc00::1": false, "fd12::1": false, "ff02::1": false,
		"::ffff:127.0.0.1": false, "::ffff:10.0.0.1": false, "64:ff9b::a00:1": false, "2002:a00:1::": false,
	}
	for ip, want := range cases {
		if got := PublicAddr(netip.MustParseAddr(ip)); got != want {
			t.Errorf("PublicAddr(%s) = %v, want %v", ip, got, want)
		}
	}
}

func TestControlChecksTheDialledAddress(t *testing.T) {
	refuse := control(false)
	if err := refuse("tcp", "8.8.8.8:443", nil); err != nil {
		t.Fatalf("public: %v", err)
	}
	for _, addr := range []string{"127.0.0.1:443", "[::1]:443", "[fe80::1%eth0]:443", "10.0.0.1:80", "not-an-address"} {
		if err := refuse("tcp", addr, nil); !errors.Is(err, ErrNotPublic) {
			t.Errorf("%s: err = %v", addr, err)
		}
	}
	loopback := control(true)
	if err := loopback("tcp", "127.0.0.1:443", nil); err != nil {
		t.Fatalf("loopback allowed: %v", err)
	}
	if err := loopback("tcp", "10.0.0.1:443", nil); !errors.Is(err, ErrNotPublic) {
		t.Fatalf("allowing loopback allows nothing else: %v", err)
	}
}

func TestClientRefusesPrivateServersAndRedirects(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer ts.Close()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, ts.URL, nil)
	if _, err := Client(Options{}).Do(req); !errors.Is(err, ErrNotPublic) {
		t.Fatalf("reached a loopback server: %v", err)
	}
	res, err := Client(Options{AllowLoopback: true}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	c := Client(Options{})
	if c.CheckRedirect == nil || !errors.Is(c.CheckRedirect(nil, nil), http.ErrUseLastResponse) {
		t.Fatal("redirects are followed")
	}
	if tr, ok := c.Transport.(*http.Transport); !ok || tr.Proxy != nil {
		t.Fatal("the client must not use a proxy")
	}
}
