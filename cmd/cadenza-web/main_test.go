package main

import (
	"bufio"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/webapp"
	"github.com/mutex-solutions/cadenza/internal/pkg/connlimit"
	"github.com/mutex-solutions/cadenza/internal/testkit/pipenet"
)

// get asks the web app's server for a 30 MB file and reads it with read. It
// returns what the server's writing ended with.
func get(t *testing.T, read func(io.Reader)) error {
	t.Helper()
	var wrote error
	synctest.Test(t, func(t *testing.T) {
		ended := make(chan error, 1)
		srv := newServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, err := w.Write(make([]byte, 30<<20))
			ended <- err
		}))
		ln := pipenet.Listen()
		go func() { _ = connlimit.Serve(srv, ln) }()
		defer srv.Close()
		c, err := ln.Dial()
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if _, err := io.WriteString(c, "GET / HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		res, err := http.ReadResponse(bufio.NewReader(c), nil)
		if err != nil {
			t.Fatal(err)
		}
		read(res.Body)
		wrote = <-ended
	})
	return wrote
}

func TestALargeFileOfTheWebAppArrivesOnASlowNetwork(t *testing.T) {
	err := get(t, func(r io.Reader) {
		part := make([]byte, 20<<10)
		for {
			time.Sleep(time.Second)
			if _, err := io.ReadFull(r, part); err != nil {
				return
			}
		}
	})
	if err != nil {
		t.Fatalf("20 KB a second: %v", err)
	}
}

func TestTheWebAppsServerLetsGoOfAClientThatStopsReading(t *testing.T) {
	if err := get(t, func(io.Reader) {}); err == nil {
		t.Fatal("the whole file was written")
	}
}

func TestWarnsAtTheStartWhenSafariKeepsNoSignInForTheAPIsName(t *testing.T) {
	const warning = "nobody can sign in with Safari or on an iPhone unless"
	for api, warns := range map[string]bool{
		"https://api.example.com":        false,
		"https://api.fritz.box":          false,
		"https://api.me.duckdns.org":     false,
		"https://api.my.home.arpa":       false,
		"https://api.home.lan":           true,
		"https://home.lan:9443":          true,
		"https://api.home.local":         true,
		"https://api.home.internal":      true,
		"https://nas:9443":               true,
		"https://192.168.1.5:9443":       true,
		"http://api.cadenza.localhost:1": true,
	} {
		cfg, err := webapp.LoadSiteConfig(func(name string) string { return map[string]string{"CADENZA_API_URL": api}[name] })
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		announce(&out, cfg)
		if got := strings.Contains(out.String(), warning); got != warns || !strings.Contains(out.String(), "listening on") {
			t.Errorf("API %s: warned = %v, want %v\n%s", api, got, warns, out.String())
		}
	}
}
