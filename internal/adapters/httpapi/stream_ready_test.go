package httpapi_test

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A new stream says where it starts: a browser that loses the connection
// before the first change then asks for what it missed.
func TestANewStreamSaysWhereItStarts(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	h.Session(t, h.Machine(t, "vm-03"), "s1")
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(c, "GET", h.srv.URL+"/api/v1/events/stream", nil)
	req.Header.Set("Authorization", "Bearer "+owner)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var id string
	for sc := bufio.NewScanner(res.Body); sc.Scan() && sc.Text() != "event: ready"; {
		if v, ok := strings.CutPrefix(sc.Text(), "id: "); ok {
			id = v
		}
	}
	if id != itoa(h.Bus.Released()) || id == "0" {
		t.Fatalf("the stream starts at %q, the last change is %d", id, h.Bus.Released())
	}
}
