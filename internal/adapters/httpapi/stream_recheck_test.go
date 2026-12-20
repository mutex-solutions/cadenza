package httpapi

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

func streamCheckServer(t *testing.T) (*testkit.Env, *httptest.Server, kernel.OwnerID, kernel.OwnerID, string) {
	t.Helper()
	e := testkit.New(t)
	owner, _ := e.Public(t)
	member, token := e.Member(t, "mai@example.com", account.RoleMember)
	api := New(Deps{Access: e.Access, Events: e.Store.Events(), Bus: e.Bus, Clock: kernel.SystemClock{},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	api.recheck = 5 * time.Millisecond
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	return e, srv, owner, member, token
}

// openAndWait opens the live stream and returns a channel closed when the
// server ends it, after the stream has sent its ready event.
func openAndWait(t *testing.T, srv *httptest.Server, token string) <-chan struct{} {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/v1/events/stream", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	ready, closed := make(chan struct{}), make(chan struct{})
	go func() {
		defer res.Body.Close()
		defer close(closed)
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			select {
			case <-ready:
			default:
				if sc.Text() == "event: ready" {
					close(ready)
				}
			}
		}
	}()
	t.Cleanup(cancel)
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("stream never opened")
	}
	return closed
}

func wantStreamClosed(t *testing.T, closed <-chan struct{}) {
	t.Helper()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("the stream stayed open after its sign-in ended")
	}
}

func TestStreamClosesWhenSessionEnds(t *testing.T) {
	e, srv, _, _, token := streamCheckServer(t)
	closed := openAndWait(t, srv, token)
	if err := e.Signin.Signout(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	wantStreamClosed(t, closed)
}

func TestStreamClosesWhenAccountSuspended(t *testing.T) {
	e, srv, owner, member, token := streamCheckServer(t)
	closed := openAndWait(t, srv, token)
	if err := e.Accounts.Suspend(context.Background(), owner, member, account.SuspendInput{Suspended: true}); err != nil {
		t.Fatal(err)
	}
	wantStreamClosed(t, closed)
}
