package diskblob

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/connlimit"
	"github.com/mutex-solutions/cadenza/internal/testkit/pipenet"
)

// slowPut uploads data at 60 kB a second through the server's own listener,
// and stops for good after stopAt bytes. The link ends during the upload.
func slowPut(t *testing.T, data []byte, stopAt int, then func(s *Store, status int, answer string, took time.Duration)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		clock := kernel.NewFakeClock(testStart)
		s, err := New(Config{Dir: t.TempDir(), BaseURL: "http://x", Secret: testSecret, Clock: clock})
		if err != nil {
			t.Fatal(err)
		}
		up, err := s.PresignPut(context.Background(), "u_1", ref(data, media.TypeOctetStream), time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		srv := &http.Server{ReadTimeout: time.Minute, Handler: s.Handler()}
		ln := pipenet.Listen()
		go func() { _ = connlimit.Serve(srv, ln) }()
		// net/http rests a moment before it closes a connection that was still sending.
		defer time.Sleep(time.Second)
		defer srv.Close()
		c, err := ln.Dial()
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		u, err := url.Parse(up.URL)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		go func() {
			_, _ = fmt.Fprintf(c, "PUT %s HTTP/1.1\r\nHost: x\r\nContent-Type: %s\r\nContent-Length: %d\r\n\r\n",
				u.RequestURI(), up.Headers["Content-Type"], len(data))
			for at := 0; at < stopAt; at += 60_000 {
				time.Sleep(time.Second)
				clock.Advance(time.Second)
				if _, err := c.Write(data[at:min(at+60_000, stopAt)]); err != nil {
					return
				}
			}
		}()
		res, err := http.ReadResponse(bufio.NewReader(c), nil)
		if err != nil {
			t.Fatal(err)
		}
		answer, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		then(s, res.StatusCode, string(answer), time.Since(start))
	})
}

func TestASlowUploadIsStored(t *testing.T) {
	data := make([]byte, 5<<20)
	slowPut(t, data, len(data), func(s *Store, status int, answer string, took time.Duration) {
		if size, ok, err := s.Stat(context.Background(), shaHex(data)); status != http.StatusOK || !ok || size != 5<<20 || err != nil {
			t.Fatalf("PUT = %d %q after %v; stored %v, %d bytes, %v", status, answer, took, ok, size, err)
		}
	})
}

func TestAnUploadThatStopsSaysWhy(t *testing.T) {
	slowPut(t, make([]byte, 5<<20), 120_000, func(_ *Store, status int, answer string, took time.Duration) {
		if status != http.StatusBadRequest || answer != cutOff+"\n" || took != 2*time.Second+2*time.Minute {
			t.Fatalf("PUT = %d %q after %v", status, answer, took)
		}
	})
}
