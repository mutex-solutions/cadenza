// Connection defaults for pooled queries and direct backup and restore sessions.

package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// Keepalives on both ends of every connection, so a session whose other end
// vanished without a word (a NAT or load balancer dropping the flow, a killed
// pod) is noticed within about a minute and a half instead of the operating
// system's two hours. On the server side that ends the backend, which
// releases the writer lock a dead server held (docs/maintainers/hosted-runbook.md).
const (
	keepaliveIdle     = 30 * time.Second
	keepaliveInterval = 10 * time.Second
	keepaliveCount    = 6
	// userTimeout ends a connection whose sent data stays unacknowledged
	// this long.
	userTimeout = 60 * time.Second
)

// serverKeepalives are the per-session settings each connection sets right
// after it connects. A value the operator already set in the connection
// string wins. They are set with a query rather than sent in the startup
// message because a connection pooler in front of Postgres (PgBouncer) refuses
// startup parameters it does not know, which would refuse every connection.
var serverKeepalives = [][2]string{
	{"tcp_keepalives_idle", fmt.Sprint(int(keepaliveIdle.Seconds()))},
	{"tcp_keepalives_interval", fmt.Sprint(int(keepaliveInterval.Seconds()))},
	{"tcp_keepalives_count", fmt.Sprint(keepaliveCount)},
	{"tcp_user_timeout", fmt.Sprint(userTimeout.Milliseconds())},
}

// applicationName names Cadenza's sessions in pg_stat_activity, so whoever
// diagnoses a held writer lock can tell them apart.
const applicationName = "cadenza-server"

// connConfig parses url, adds the application name and a dialer with
// client-side keepalives, and returns the query that sets the server-side
// keepalives the operator did not set ("" when they set them all).
func connConfig(url string) (*pgx.ConnConfig, string, error) {
	cfg, err := parseURL(url)
	if err != nil {
		return nil, "", err
	}
	if _, set := cfg.RuntimeParams["application_name"]; !set {
		cfg.RuntimeParams["application_name"] = applicationName
	}
	d := &net.Dialer{Timeout: cfg.ConnectTimeout, KeepAliveConfig: net.KeepAliveConfig{
		Enable: true, Idle: keepaliveIdle, Interval: keepaliveInterval, Count: keepaliveCount}}
	cfg.DialFunc = d.DialContext
	return cfg, keepaliveQuery(cfg.RuntimeParams), nil
}

// address is the host and port of url, without its secrets.
func address(url string) string {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return "" // openDB already refused it
	}
	return net.JoinHostPort(cfg.Host, fmt.Sprint(cfg.Port))
}

// keepaliveQuery sets each server-side keepalive that params (the startup
// parameters, with options) leave unset, in one statement.
func keepaliveQuery(params map[string]string) string {
	var sets []string
	for _, kv := range serverKeepalives {
		if _, set := params[kv[0]]; set || strings.Contains(params["options"], kv[0]) {
			continue
		}
		sets = append(sets, fmt.Sprintf("set_config('%s', '%s', false)", kv[0], kv[1]))
	}
	if len(sets) == 0 {
		return ""
	}
	return "SELECT " + strings.Join(sets, ", ")
}

// switchJITOff keeps Postgres from compiling the queries of this connection
// (JIT). Ours are short: compiling one can take longer than running it.
const switchJITOff = "set_config('jit', 'off', false)"

// setsJITOff reports whether the operator left JIT to us: any JIT setting in
// params, by itself or in options, is their choice.
func setsJITOff(params map[string]string) bool {
	for name := range params {
		if strings.HasPrefix(strings.ToLower(name), "jit") {
			return false
		}
	}
	return !strings.Contains(strings.ToLower(params["options"]), "jit")
}

// setUpSession runs keepalives ("" for none) on a new connection and, with
// jitOff, switches JIT off in the same round trip. A server that refuses the
// JIT setting is only slower: the connection goes on without it.
func setUpSession(ctx context.Context, conn *pgx.Conn, keepalives string, jitOff bool) error {
	if jitOff {
		query := "SELECT " + switchJITOff
		if keepalives != "" {
			query = keepalives + ", " + switchJITOff
		}
		if _, err := conn.Exec(ctx, query); err == nil {
			return nil
		} else if conn.IsClosed() {
			return fmt.Errorf("set up the connection: %w", err)
		}
	}
	if keepalives == "" {
		return nil
	}
	if _, err := conn.Exec(ctx, keepalives); err != nil {
		return fmt.Errorf("set the connection's TCP keepalives: %w", err)
	}
	return nil
}

// openDB opens a pool to url with the connection defaults, through wrap when
// it is set. It does not connect; call PingContext for that.
func openDB(url string, wrap sqlstore.DriverWrapper) (*sql.DB, error) {
	cfg, query, err := connConfig(url)
	if err != nil {
		return nil, err
	}
	jitOff := setsJITOff(cfg.RuntimeParams)
	kept := &readOnlySessions{}
	kept.watch(cfg)
	connector := stdlib.GetConnector(*cfg, stdlib.OptionAfterConnect(func(ctx context.Context, conn *pgx.Conn) error {
		registerParameters(conn.TypeMap())
		if err := setUpSession(ctx, conn, query, jitOff); err != nil {
			return errors.Join(err, conn.Close(ctx)) // the driver leaves it open
		}
		kept.opened(conn.PgConn())
		return nil
	}), stdlib.OptionResetSession(func(_ context.Context, conn *pgx.Conn) error {
		if kept.outdated(conn.PgConn()) {
			return driver.ErrBadConn // the pool closes it and takes another
		}
		return nil
	}))
	if mayHoldPassword(cfg) {
		connector = quietConnector{connector}
	}
	if wrap == nil {
		return sql.OpenDB(awayConnector{connector}), nil
	}
	return sql.OpenDB(awayConnector{wrappedConnector{Connector: connector, wrap: wrap}}), nil
}

// With nopgxregisterdefaulttypes, exec and simple protocol still need the
// Go types we bind: Postgres doesn't supply parameter OIDs in those modes.
func registerParameters(m *pgtype.Map) {
	m.RegisterDefaultPgType("", "text")
	m.RegisterDefaultPgType(false, "bool")
	m.RegisterDefaultPgType(0, "int8")
	m.RegisterDefaultPgType(int32(0), "int4")
	m.RegisterDefaultPgType(int64(0), "int8")
	m.RegisterDefaultPgType(time.Time{}, "timestamptz")
}

// awayConnector says of a connection that can't be made that the database is
// away.
type awayConnector struct{ driver.Connector }

func (c awayConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	return conn, sqlstore.AwayConnect(err)
}

// Adapt Open for one connection at a time. The pool supplies a different
// deadline for each dial, including the session setup that follows it.
type connectorDriver func() (driver.Conn, error)

func (open connectorDriver) Open(string) (driver.Conn, error) { return open() }

type wrappedConnector struct {
	driver.Connector
	wrap sqlstore.DriverWrapper
}

func (c wrappedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	open := connectorDriver(func() (driver.Conn, error) { return c.Connector.Connect(ctx) })
	return c.wrap(open).Open("")
}
