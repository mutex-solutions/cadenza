package main

import (
	"bufio"
	"io"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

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
