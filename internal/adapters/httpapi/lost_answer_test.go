package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/hostclient"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// losing reaches one test server and loses the answer to the next new copy,
// after the server made it.
type losing struct {
	toServer
	lose bool
}

func (l *losing) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		return http.DefaultTransport.RoundTrip(r) // a file's own upload link
	}
	res, err := l.toServer.RoundTrip(r)
	if err == nil && l.lose && r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/incoming/copies") {
		l.lose = false
		_ = res.Body.Close()
		return nil, errors.New("connection reset")
	}
	return res, err
}

// Over the real API of both servers: a person's copy whose answer was lost
// is listed as not confirmed, sending again makes no second one, and taking
// it back reaches the person.
func TestSendWhoseAnswerWasLostBetweenTwoServers(t *testing.T) {
	w := newWorld(t)
	base, err := url.Parse(w.host.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	wire := &losing{toServer: toServer{base}, lose: true}
	hc := hostclient.New(&http.Client{Transport: wire}, "test")
	e := w.home.Env
	home := sharing.NewService(sharing.Deps{Store: e.Store.Sharing(), Artifacts: e.Library, Files: e.Files, Remote: hc,
		Renderer: testkit.Markdown{}, Accounts: e.Accounts, Clock: e.Clock, Publisher: e.Bus, BaseURL: e.BaseURL, AllowLoopback: true})
	ctx := context.Background()
	in := sharing.SendInput{To: "@bao", HostID: w.hostID}
	if _, err := home.Send(ctx, w.ownerID, w.thread, in); !kernel.Is(err, kernel.KindUnavailable) || !strings.Contains(err.Error(), "connection reset") {
		t.Fatalf("a send whose answer was lost: %v", err)
	}
	w.wantCopyState(t, spec.CopyUnconfirmed)
	if n := len(w.shared(t, w.bao)); n != 1 {
		t.Fatalf("bao has %d requests after the lost answer, want the one that arrived", n)
	}
	sent, err := home.Send(ctx, w.ownerID, w.thread, in)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(w.shared(t, w.bao)); n != 1 {
		t.Fatalf("bao has %d requests after sending again, want one", n)
	}
	w.wantCopyState(t, spec.CopySent)
	if err := home.RemoveCopy(ctx, w.ownerID, sent.ID); err != nil {
		t.Fatal(err)
	}
	if n := len(w.shared(t, w.bao)); n != 0 {
		t.Fatalf("bao still has %d after it was taken back", n)
	}

	// Removing without sending again asks by the sender's own id.
	wire.lose = true
	other := w.post(t, "Second plan", "")
	if _, err := home.Send(ctx, w.ownerID, other, in); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("a send whose answer was lost: %v", err)
	}
	if n := len(w.shared(t, w.bao)); n != 1 {
		t.Fatalf("bao has %d requests, want one", n)
	}
	list, err := home.Copies(ctx, w.ownerID, other)
	if err != nil || len(list.Copies) != 1 {
		t.Fatalf("copies %+v %v", list, err)
	}
	if err := home.RemoveCopy(ctx, w.ownerID, list.Copies[0].ID); err != nil {
		t.Fatal(err)
	}
	if n := len(w.shared(t, w.bao)); n != 0 {
		t.Fatalf("bao still has %d after the copy was removed", n)
	}
}
