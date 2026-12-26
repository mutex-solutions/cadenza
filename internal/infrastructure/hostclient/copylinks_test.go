package hostclient

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Who accepted a copy by link, and taking one of them out, are asked of its
// host under the copy's address there. No id or cursor changes where a call goes.
func TestReadersOfACopyAreAskedFromTheHost(t *testing.T) {
	var got, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got, body = r.Method+" "+r.URL.RequestURI(), string(b)
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = w.Write([]byte(`{"state":"sent","one_person":true,"used":true,"people":[{"id":"o_b","handle":"bao","name":"Bao","accepted_at":7}],"next":"7.o_b"}`))
	}))
	defer srv.Close()
	c, conn := New(nil, "test"), sharing.Conn{URL: srv.URL, Key: "k"}
	out, err := c.Readers(context.Background(), conn, "c_1", "")
	if err != nil || got != "GET /api/v1/incoming/copies/c_1/status" || !out.OnePerson || !out.Used || out.State != "sent" || out.Next != "7.o_b" ||
		len(out.People) != 1 || out.People[0] != (sharing.CopyReader{ID: "o_b", Handle: "bao", Name: "Bao", AcceptedAt: 7}) {
		t.Errorf("%s: %+v %v", got, out, err)
	}
	if _, err := c.Readers(context.Background(), conn, "c_1", "7.o_b&x=1"); err != nil || got != "GET /api/v1/incoming/copies/c_1/status?after=7.o_b%26x%3D1" {
		t.Errorf("the next page: %s %v", got, err)
	}
	if err := c.TakeOut(context.Background(), conn, "c_1", "../o_b"); err != nil || got != "POST /api/v1/incoming/copies/c_1/recipients/..%2Fo_b/remove" || body != "{}" {
		t.Errorf("taking one out: %s %s %v", got, body, err)
	}
}
