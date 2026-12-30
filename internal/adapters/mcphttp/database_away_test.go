package mcphttp_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/mcphttp"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// awayStore is a database that is away when a session key is looked up.
type awayStore struct{ access.Store }

func (awayStore) GetAgentSessionByKeyHash(context.Context, string) (*accessdomain.AgentSession, *accessdomain.Machine, error) {
	err := kernel.Unavailable("the server's database is not available right now").WithFix("try again shortly").WithReason(kernel.ReasonDatabaseAway)
	err.Err = errors.New("dial tcp 10.0.0.5:5432: connection refused")
	return nil, nil, err
}

// While the database is away nobody can say that a key is wrong: the agent
// hears to try again, and not that it needs another key.
func TestADatabaseThatIsAwayRefusesNoKey(t *testing.T) {
	_, srv, key := setupDeps(t, func(e *testkit.Env, d *mcphttp.Deps) {
		d.Access = access.NewService(awayStore{e.Store.Access()}, e.Clock, e.Bus)
	})
	req, _ := http.NewRequest("POST", srv.URL, strings.NewReader("{}"))
	res, err := bearer{key, http.DefaultTransport}.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if s := string(body); res.StatusCode != http.StatusServiceUnavailable || res.Header.Get("WWW-Authenticate") != "" ||
		!strings.Contains(s, "try again shortly") || strings.Contains(s, "10.0.0.5") {
		t.Fatalf("%d %s", res.StatusCode, s)
	}
}
