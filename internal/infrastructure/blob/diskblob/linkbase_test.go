package diskblob

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/linkbase"
)

// A request that names the address its client used gets links at that
// address, and they work at any address the server answers on: the
// signature covers the file and the grant, not the host.
func TestLinksFollowTheRequestsAddress(t *testing.T) {
	e := newEnv(t, 0)
	data := []byte("an image")
	lan := "http://192.168.100.102:18580"
	ctx := linkbase.With(context.Background(), lan)

	up, err := e.store.PresignPut(ctx, "u_1", ref(data, media.TypePNG), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	get, err := e.store.PresignGet(ctx, shaHex(data), media.TypePNG, "a.png", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := e.store.PresignGet(context.Background(), shaHex(data), media.TypePNG, "a.png", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	for name, link := range map[string]string{"put": up.URL, "get": get.URL} {
		if !strings.HasPrefix(link, lan+PathPrefix) {
			t.Errorf("%s link = %s, want it at %s", name, link, lan)
		}
	}
	if !strings.HasPrefix(plain.URL, e.srv.URL+PathPrefix) {
		t.Errorf("link with no request address = %s, want BaseURL %s", plain.URL, e.srv.URL)
	}

	// Follow both links on the test server's own address.
	here := func(link string) string {
		u, _ := url.Parse(link)
		return e.srv.URL + u.RequestURI()
	}
	if resp, b := do(t, up.Method, here(up.URL), data, up.Headers); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT = %d %s", resp.StatusCode, b)
	}
	if resp, b := do(t, http.MethodGet, here(get.URL), nil, nil); resp.StatusCode != http.StatusOK || !bytes.Equal(b, data) {
		t.Fatalf("GET = %d %q", resp.StatusCode, b)
	}
}

func TestFileLinksFollowTheAddressSetForThemAlone(t *testing.T) {
	e := newEnv(t, 0)
	lan := "http://192.168.100.102:18580"
	get, err := e.store.PresignGet(linkbase.WithFiles(context.Background(), lan), shaHex([]byte("x")), media.TypePNG, "a.png", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(get.URL, lan+PathPrefix) {
		t.Errorf("link = %s, want it at %s", get.URL, lan)
	}
}
