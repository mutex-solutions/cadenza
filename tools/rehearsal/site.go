package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver
	_ "modernc.org/sqlite"             // registers the "sqlite" driver
)

const (
	enginePostgres = "postgres"
	engineSQLite   = "sqlite"
)

// postgres is the PostgreSQL server the rehearsal may do anything to.
type postgres struct {
	url string // without a database: postgres://user:password@host:port
	// tools runs pg_dump and pg_restore of the same version, e.g. "docker exec -i name".
	tools []string
}

// site is one server's data: its folder and its database.
type site struct {
	name string
	dir  string
	pg   *postgres // nil: SQLite in the folder
}

func (s site) engine() string {
	if s.pg != nil {
		return enginePostgres
	}
	return engineSQLite
}

func (s site) data() string { return filepath.Join(s.dir, "data") }

func (s site) file() string { return filepath.Join(s.data(), "cadenza.db") }

// plainRole owns the servers' databases and signs the servers in. It is no
// superuser, as on a real server, so a migration that needs one fails here.
const plainRole = "cadenza"

// database is the server's CADENZA_DATABASE.
func (s site) database() string {
	if s.pg == nil {
		return "sqlite:" + s.file()
	}
	u, err := url.Parse(s.pg.address(s.name))
	if err != nil {
		return s.pg.address(s.name)
	}
	u.User = url.UserPassword(plainRole, plainRole)
	return u.String()
}

func (p *postgres) address(database string) string {
	return p.url + "/" + database + "?sslmode=disable"
}

// open is the rehearsal's own way in; on PostgreSQL as the superuser.
func (s site) open() (*sql.DB, error) {
	if s.pg != nil {
		return sql.Open("pgx", s.pg.address(s.name))
	}
	return sql.Open("sqlite", "file:"+s.file()+"?_pragma=busy_timeout(10000)")
}

// exec runs statements on the site's database.
func (s site) exec(ctx context.Context, statements ...string) error {
	db, err := s.open()
	if err != nil {
		return err
	}
	defer db.Close()
	return execAll(ctx, db, statements)
}

func execAll(ctx context.Context, db *sql.DB, statements []string) error {
	for _, q := range statements {
		if _, err := db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("%s: %w", clip(q, 80), err)
		}
	}
	return nil
}

func (p *postgres) exec(ctx context.Context, statements ...string) error {
	return site{name: "postgres", pg: p}.exec(ctx, statements...)
}

// waitForDisk says if PostgreSQL waits until the disk has each change. Only a
// crash of PostgreSQL itself needs that, which is not tried; on a busy disk
// it makes the parts that are not measured take minutes.
func (r *run) waitForDisk(ctx context.Context, on bool) {
	if r.pg == nil {
		return
	}
	r.report.failed(r.pg.exec(ctx, fmt.Sprintf("ALTER SYSTEM SET fsync = %t", on), "SELECT pg_reload_conf()"), "set fsync")
}

// newSite is an empty place under root.
func newSite(ctx context.Context, root, name string, pg *postgres) (site, error) {
	s := site{name: name, dir: filepath.Join(root, name), pg: pg}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return s, err
	}
	if pg == nil {
		return s, nil
	}
	return s, pg.exec(ctx, fmt.Sprintf(`DO $$ BEGIN CREATE ROLE %s LOGIN PASSWORD '%s'; EXCEPTION WHEN duplicate_object THEN NULL; END $$`, plainRole, plainRole),
		"CREATE DATABASE "+name+" OWNER "+plainRole)
}

// clone copies a site whose server is stopped.
func (s site) clone(ctx context.Context, name string) (site, error) {
	c := site{name: name, dir: filepath.Join(filepath.Dir(s.dir), name), pg: s.pg}
	if err := copyTree(s.data(), c.data()); err != nil {
		return c, err
	}
	if s.pg == nil {
		return c, nil
	}
	return c, s.pg.exec(ctx, "CREATE DATABASE "+name+" OWNER "+plainRole+" TEMPLATE "+s.name)
}

func (s site) remove(ctx context.Context) error {
	if s.pg != nil {
		if err := s.pg.exec(ctx, "DROP DATABASE IF EXISTS "+s.name+" WITH (FORCE)"); err != nil {
			return err
		}
	}
	return os.RemoveAll(s.dir)
}

// dump writes the database with pg_dump, as an operator does before an upgrade.
func (s site) dump(ctx context.Context, file string) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	defer f.Close()
	return s.pg.tool(ctx, nil, f, "pg_dump", "--format=custom", "--username="+plainRole, s.name)
}

// restore loads a dump into the site's empty database.
func (s site) restore(ctx context.Context, file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	return s.pg.tool(ctx, f, nil, "pg_restore", "--exit-on-error", "--username="+plainRole, "--dbname="+s.name)
}

func (p *postgres) tool(ctx context.Context, in io.Reader, out io.Writer, args ...string) error {
	args = append(append([]string{}, p.tools...), args...)
	cmd := exec.CommandContext(ctx, args[0], args[1:]...) //nolint:gosec // the operator names the command
	var stderr strings.Builder
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w: %s", strings.Join(args, " "), err, clip(stderr.String(), 500))
	}
	return nil
}

func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o700)
		}
		return copyFile(path, filepath.Join(to, rel))
	})
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
