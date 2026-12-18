package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// Keepalives on both ends of every connection, so a session whose other end
// vanished without a word (a NAT or load balancer dropping the flow, a killed
// pod) is noticed within about a minute and a half instead of the operating
// system's two hours. On the server side that ends the backend, which
// releases the writer lock a dead server held (docs/hosted/runbook.md).
const (
	keepaliveIdle     = 30 * time.Second
	keepaliveInterval = 10 * time.Second
	keepaliveCount    = 6
	// userTimeout ends a connection whose sent data stays unacknowledged
	// this long.
	userTimeout = 60 * time.Second
)

// serverKeepalives are the per-session settings sent in the startup message.
// A value the operator already set in the connection string wins.
var serverKeepalives = [][2]string{
	{"tcp_keepalives_idle", fmt.Sprint(int(keepaliveIdle.Seconds()))},
	{"tcp_keepalives_interval", fmt.Sprint(int(keepaliveInterval.Seconds()))},
	{"tcp_keepalives_count", fmt.Sprint(keepaliveCount)},
	{"tcp_user_timeout", fmt.Sprint(userTimeout.Milliseconds())},
}

// applicationName names Cadenza's sessions in pg_stat_activity, so whoever
// diagnoses a held writer lock can tell them apart.
const applicationName = "cadenza-server"

// connConfig parses url and adds the keepalive settings and application name
// it does not set itself.
func connConfig(url string) (*pgx.ConnConfig, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	addConnDefaults(cfg)
	return cfg, nil
}

// addConnDefaults sets the server-side keepalives, the application name and
// a dialer with client-side keepalives, leaving whatever the operator set.
func addConnDefaults(cfg *pgx.ConnConfig) {
	options := cfg.RuntimeParams["options"]
	for _, kv := range serverKeepalives {
		if _, set := cfg.RuntimeParams[kv[0]]; set || strings.Contains(options, kv[0]) {
			continue
		}
		cfg.RuntimeParams[kv[0]] = kv[1]
	}
	if _, set := cfg.RuntimeParams["application_name"]; !set {
		cfg.RuntimeParams["application_name"] = applicationName
	}
	d := &net.Dialer{Timeout: cfg.ConnectTimeout, KeepAliveConfig: net.KeepAliveConfig{
		Enable: true, Idle: keepaliveIdle, Interval: keepaliveInterval, Count: keepaliveCount}}
	cfg.DialFunc = d.DialContext
}

// openDB opens a pool to url with the connection defaults, through wrap when
// it is set. It does not connect; call PingContext for that.
func openDB(url string, wrap sqlstore.DriverWrapper) (*sql.DB, error) {
	cfg, err := connConfig(url)
	if err != nil {
		return nil, err
	}
	connector := stdlib.GetConnector(*cfg)
	if wrap == nil {
		return sql.OpenDB(connector), nil
	}
	return sql.OpenDB(wrappedConnector{drv: wrap(connectorDriver{connector})}), nil
}

// connectorDriver opens connections from a parsed configuration, so a
// wrapped driver keeps the defaults the connection string lacks.
type connectorDriver struct{ c driver.Connector }

func (d connectorDriver) Open(string) (driver.Conn, error) { return d.c.Connect(context.Background()) }

// wrappedConnector opens every connection through a wrapped driver.
type wrappedConnector struct{ drv driver.Driver }

func (c wrappedConnector) Connect(context.Context) (driver.Conn, error) { return c.drv.Open("") }

func (c wrappedConnector) Driver() driver.Driver { return c.drv }
