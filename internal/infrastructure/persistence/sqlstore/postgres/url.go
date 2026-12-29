package postgres

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/jackc/pgx/v5"
)

// The database's address holds its password. The driver's own errors repeat
// the address, and hide the password only where they can tell which part it
// is, so what is wrong with an address is said here in our words, without it.

const encodeIt = "in a user name or password write %40 for @, %3A for :, %2F for /, %3F for ?, %23 for #, %25 for % and %20 for a space"

var errMisplacedAt = errors.New("CADENZA_DATABASE: there is an @ in the wrong place; " + encodeIt)

// parseURL reads the database's address.
func parseURL(url string) (*pgx.ConnConfig, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, errors.New("CADENZA_DATABASE: " + wrongPart(err))
	}
	hosts := []string{cfg.Host}
	for _, f := range cfg.Fallbacks {
		hosts = append(hosts, f.Host)
	}
	for _, h := range hosts {
		if strings.Contains(h, "@") && !strings.HasPrefix(h, "/") { // a path is a socket's folder
			return nil, errMisplacedAt
		}
	}
	return cfg, nil
}

// wrongPart names the part of the address the driver can't read.
func wrongPart(err error) string {
	said := func(what string) bool { return strings.Contains(err.Error(), "`: "+what) }
	var file *fs.PathError
	switch {
	case errors.As(err, &file):
		return fmt.Sprintf("a certificate, key or password file it names can't be read (%v)", file.Err)
	case said("failed to parse as URL"):
		return "it is not a valid address; " + encodeIt
	case said("invalid port"):
		return "the port is not a number from 1 to 65535; " + encodeIt
	case said("failed to configure TLS"):
		return "a TLS setting is wrong (sslmode, sslrootcert, sslcert, sslkey)"
	}
	return "a setting after the ? is wrong"
}

// connectOne opens one connection to the database at url.
func connectOne(ctx context.Context, url string) (*pgx.Conn, error) {
	cfg, err := parseURL(url)
	if err != nil {
		return nil, err
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil && mayHoldPassword(cfg) {
		return nil, errMisplacedAt
	}
	return conn, err
}

// mayHoldPassword reports whether the database's name, which errors repeat,
// has an @: of postgres://user:12/34@host the driver takes 34@host for it.
// The name may be a real one, so it counts only once connecting failed.
func mayHoldPassword(cfg *pgx.ConnConfig) bool { return strings.Contains(cfg.Database, "@") }

// quietConnector says why connecting failed without the database's name.
type quietConnector struct{ driver.Connector }

func (c quietConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, errMisplacedAt
	}
	return conn, nil
}
