// Connection defaults and parameter encoding without a running database.

package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mutex-solutions/cadenza/internal/pkg/sqlwatch"
)

func TestParametersWithoutStatementDescription(t *testing.T) {
	m := pgtype.NewMap()
	registerParameters(m)
	for _, tc := range []struct {
		value any
		want  string
	}{
		{"table", "table"}, {true, "t"}, {7, "7"}, {int32(42), "42"},
		{int64(1 << 40), "1099511627776"}, {sql.NullInt64{Int64: 8, Valid: true}, "8"},
		{time.Unix(0, 0).UTC(), "1970-01-01 00:00:00Z"},
	} {
		var q pgx.ExtendedQueryBuilder
		if err := q.Build(m, nil, []any{tc.value}); err != nil {
			t.Errorf("encode %T: %v", tc.value, err)
		} else if got := string(q.ParamValues[0]); got != tc.want {
			t.Errorf("encode %T = %q, want %q", tc.value, got, tc.want)
		}
	}
}

// Every connection asks Postgres to probe a silent client, so a dead
// server's session (and the writer lock it holds) ends within minutes. The
// settings are set after connecting, never in the startup message, which a
// pooler in front of Postgres would refuse.
func TestConnConfigAddsKeepalives(t *testing.T) {
	cfg, query, err := connConfig("postgres://u:p@db.example.com:5432/cadenza?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	want := "SELECT set_config('tcp_keepalives_idle', '30', false), set_config('tcp_keepalives_interval', '10', false), " +
		"set_config('tcp_keepalives_count', '6', false), set_config('tcp_user_timeout', '60000', false)"
	if query != want {
		t.Fatalf("query = %q, want %q", query, want)
	}
	for _, k := range []string{"tcp_keepalives_idle", "tcp_user_timeout"} {
		if _, set := cfg.RuntimeParams[k]; set {
			t.Errorf("%s is sent in the startup message", k)
		}
	}
	if got := cfg.RuntimeParams["application_name"]; got != "cadenza-server" {
		t.Errorf("application_name = %q", got)
	}
	if cfg.DialFunc == nil {
		t.Fatal("no dialer with client-side keepalives")
	}
}

// What the operator put in CADENZA_DATABASE wins, as a parameter or inside
// options.
func TestConnConfigKeepsTheOperatorsSettings(t *testing.T) {
	cfg, query, err := connConfig("postgres://u:p@db.example.com/cadenza?tcp_keepalives_idle=120&application_name=mine" +
		"&options=-c%20tcp_user_timeout%3D5000")
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.RuntimeParams["application_name"]; got != "mine" {
		t.Errorf("application_name = %q, want the operator's", got)
	}
	want := "SELECT set_config('tcp_keepalives_interval', '10', false), set_config('tcp_keepalives_count', '6', false)"
	if query != want {
		t.Fatalf("query = %q, want %q", query, want)
	}
	_, query, err = connConfig("postgres://u:p@db/c?tcp_keepalives_idle=1&tcp_keepalives_interval=1&tcp_keepalives_count=1&tcp_user_timeout=1")
	if err != nil || query != "" {
		t.Fatalf("every setting given: query %q, %v", query, err)
	}
}

func TestConnConfigRefusesABadURL(t *testing.T) {
	if _, err := openDB("postgres://u:p@db.example.com:notaport/cadenza", nil); err == nil {
		t.Fatal("a bad URL opened")
	}
}

type cancellationProbe struct{ driver.Connector }

func (cancellationProbe) Connect(ctx context.Context) (driver.Conn, error) {
	return nil, ctx.Err()
}

func TestMonitoredConnectHonorsCancellation(t *testing.T) {
	watch := new(sqlwatch.Watch)
	connector := wrappedConnector{Connector: cancellationProbe{}, wrap: watch.Wrap}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := connector.Connect(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("monitored connector lost cancellation: %v", err)
	}
	if n := watch.Open.Load(); n != 0 {
		t.Errorf("counted %d connections after failed dial", n)
	}
}
