// Whether PostgreSQL compiles the server's queries (JIT), per connection.

package postgres

import (
	"database/sql"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgproto3"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// pooler answers like a connection pooler: it refuses start settings it does
// not know. It refuses queries that name one of refuses, too.
type pooler struct {
	refuses string
	mu      sync.Mutex
	queries []string
}

func (p *pooler) listen(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var open sync.WaitGroup
	open.Go(func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			open.Go(func() { defer c.Close(); p.serve(c) })
		}
	})
	t.Cleanup(func() { l.Close(); open.Wait() })
	return "postgres://u:p@" + l.Addr().String() + "/cadenza?sslmode=disable"
}

func (p *pooler) serve(c net.Conn) {
	b := pgproto3.NewBackend(c, c)
	refuse := func(severity, message string) {
		b.Send(&pgproto3.ErrorResponse{Severity: severity, SeverityUnlocalized: severity, Code: "42501", Message: message})
	}
	first, err := b.ReceiveStartupMessage()
	if err != nil {
		return
	}
	start, ok := first.(*pgproto3.StartupMessage)
	if !ok {
		return
	}
	for name := range start.Parameters {
		if !slices.Contains([]string{"user", "database", "application_name", "client_encoding"}, name) {
			refuse("FATAL", "unsupported startup parameter: "+name)
			_ = b.Flush()
			return
		}
	}
	b.Send(&pgproto3.AuthenticationOk{})
	for {
		b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
		if b.Flush() != nil {
			return
		}
		m, err := b.Receive()
		if err != nil {
			return
		}
		q, ok := m.(*pgproto3.Query)
		if !ok {
			return // the client says goodbye
		}
		p.mu.Lock()
		p.queries = append(p.queries, q.String)
		p.mu.Unlock()
		if p.refuses != "" && strings.Contains(q.String, p.refuses) {
			refuse("ERROR", "permission denied to set parameter")
			continue
		}
		b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
	}
}

// connect opens one connection as the server does and returns what it asked.
func (p *pooler) connect(t *testing.T, settings string) ([]string, error) {
	t.Helper()
	db, err := openDB(p.listen(t)+settings, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(t.Context())
	if err == nil {
		err = conn.Close()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.queries), err
}

const (
	setsJIT       = "set_config('jit', 'off', false)"
	setsKeepalive = "set_config('tcp_keepalives_idle', '30', false)"
)

func TestJITIsSwitchedOffThroughAPooler(t *testing.T) {
	asked, err := new(pooler).connect(t, "")
	if err != nil {
		t.Fatalf("the pooler refused the connection: %v", err)
	}
	if len(asked) != 1 || !strings.Contains(asked[0], setsJIT) || !strings.Contains(asked[0], setsKeepalive) {
		t.Errorf("asked %q, want one query that sets the keepalives and jit", asked)
	}
}

// A server that won't let us choose costs speed, never the connection, and
// the keepalives are set all the same.
func TestARefusedJITSettingKeepsTheConnection(t *testing.T) {
	asked, err := (&pooler{refuses: "jit"}).connect(t, "")
	if err != nil {
		t.Fatalf("lost the connection over jit: %v", err)
	}
	if last := asked[len(asked)-1]; strings.Contains(last, "jit") || !strings.Contains(last, setsKeepalive) {
		t.Errorf("last asked %q, want the keepalives alone", last)
	}
}

func TestRefusedKeepalivesStillFailTheConnection(t *testing.T) {
	if _, err := (&pooler{refuses: "tcp_keepalives"}).connect(t, ""); err == nil || !strings.Contains(err.Error(), "keepalives") {
		t.Errorf("error = %v, want the keepalives named", err)
	}
}

// Whoever chose something about JIT in the database's address keeps it, also
// a threshold, which means nothing with JIT off.
func TestTheAddressDecidesAboutJIT(t *testing.T) {
	for settings, want := range map[string]bool{
		"":                                  true,
		"&options=-c%20work_mem%3D8MB":      true,
		"&jit=on":                           false,
		"&jit=off":                          false,
		"&JIT=on":                           false,
		"&jit_above_cost=500000":            false,
		"&options=-c%20jit%3Don":            false,
		"&options=-c%20JIT%3Don":            false,
		"&options=--jit-above-cost%3D90000": false,
	} {
		cfg, _, err := connConfig("postgres://u:p@db/cadenza?sslmode=disable" + settings)
		if err != nil {
			t.Fatal(err)
		}
		if got := setsJITOff(cfg.RuntimeParams); got != want {
			t.Errorf("%q: switches JIT off %v, want %v", settings, got, want)
		}
	}
}

// What a real server says about the connection, as a role that only owns its
// database.
func TestJITOnARealServer(t *testing.T) {
	dsn := openPlainRole(t)
	// A set_config found before PostgreSQL's own stands for a server that
	// refuses the setting: plain PostgreSQL lets every role choose it.
	storetest.PostgresExec(t, dsn, `CREATE SCHEMA strict`)
	storetest.PostgresExec(t, dsn, `CREATE FUNCTION strict.set_config(name text, value text, local boolean) RETURNS text LANGUAGE plpgsql AS $$
BEGIN
  IF name = 'jit' THEN RAISE insufficient_privilege USING MESSAGE = 'permission denied to set parameter "jit"'; END IF;
  RETURN pg_catalog.set_config(name, value, local);
END $$`)
	for _, tc := range []struct{ name, key, value, jit string }{
		{"nothing chosen", "", "", "off"},
		{"chosen in the address", "jit", "on", "on"},
		{"chosen in options", "options", "-cjit=on", "on"},
		{"refused", "search_path", "strict,pg_catalog", "on"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, err := url.Parse(dsn)
			if err != nil {
				t.Fatal(err)
			}
			q := u.Query()
			if tc.key != "" {
				q.Set(tc.key, tc.value)
			}
			u.RawQuery = q.Encode()
			db, err := openDB(u.String(), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			var jit, idle, other string
			if err := db.QueryRow(`SELECT current_setting('jit'), current_setting('tcp_keepalives_idle')`).Scan(&jit, &idle); err != nil {
				t.Fatal(err)
			}
			if jit != tc.jit || idle != "30" {
				t.Errorf("jit = %s, tcp_keepalives_idle = %s; want %s and 30", jit, idle, tc.jit)
			}
			admin, err := sql.Open("pgx", os.Getenv("CADENZA_TEST_POSTGRES"))
			if err != nil {
				t.Fatal(err)
			}
			defer admin.Close()
			if err := admin.QueryRow(`SELECT current_setting('jit')`).Scan(&other); err != nil || other != "on" {
				t.Errorf("another connection has jit = %s (%v), want the server's own on", other, err)
			}
		})
	}
}
