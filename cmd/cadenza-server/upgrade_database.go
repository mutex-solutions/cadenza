// Whether an upgrade changes the database: each program tells the schemas it
// has, and the same ones mean no change.
package main

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/selfupdate"
)

// schemaLine is what `cadenza-server version --schema` prints. Releases
// before v0.3.16 print their version there.
var schemaLine = regexp.MustCompile(`^sqlite [0-9]+ postgres [0-9]+$`)

// databaseSchemas are the newest database schemas this program has.
func databaseSchemas() (string, error) {
	sqlite, err := sqlstore.LatestVersion("sqlite")
	if err != nil {
		return "", err
	}
	postgres, err := sqlstore.LatestVersion("postgres")
	return fmt.Sprintf("sqlite %d postgres %d", sqlite, postgres), err
}

// binarySchemas asks the program at path for its schemas.
func binarySchemas(ctx context.Context, path string) string {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "version", "--schema").Output()
	if line := strings.TrimSpace(string(out)); err == nil && schemaLine.MatchString(line) {
		return line
	}
	return ""
}

// sayingChanges is the probe of an upgrade to version want. The first time the
// new program ran, still beside the old one, it says what the program does to
// the database, and sets same when that is nothing.
func (u upgrader) sayingChanges(current, want string, same *bool) selfupdate.Probe {
	said := false
	return func(ctx context.Context, path string) (string, error) {
		got, err := u.probe(ctx, path)
		if said || err != nil || strings.TrimPrefix(got, "v") != want {
			return got, err
		}
		said = true
		mine, err := databaseSchemas()
		if err != nil {
			return "", err
		}
		switch u.schemas(ctx, path) {
		case "":
			u.sayBackup(current, want, "may update")
		case mine:
			*same = true
			fmt.Fprintf(u.out, "v%s makes no database changes since v%s.\n", want, current)
		default:
			u.sayBackup(current, want, "updates")
		}
		return got, nil
	}
}
