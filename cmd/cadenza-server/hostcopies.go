package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

const hostCopiesUsage = "usage: cadenza-server host-copies <backup file or time>"

const hostCopiesHelp = hostCopiesUsage + `

Lists, as JSON, the copies and public pages on other servers that were made,
changed or removed after a backup. Run it before you restore that backup: a
restore changes this server only, and afterwards nothing here knows about them.
Give the backup's file, or a time such as 2026-12-26T08:00:00Z. It only reads;
run it with the server's settings, version and system user, also while the
server runs. Each line has a "change":

  made     the other server keeps it, and this one won't list it any more. What
           must not stay open has to be unpublished before the restore.
  changed  the other server keeps the newer text, switch, end or address, and
           this one shows the older ones.
  removed  it is gone there, and this server lists it again. Unpublish it again.

Links and accounts on this server itself are not in the list.
`

// runHostCopies prints what a restore can't undo on other servers.
func runHostCopies(cfg app.Config, args []string) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return errors.New(hostCopiesUsage)
	}
	since, err := time.Parse(time.RFC3339, args[0])
	if err != nil {
		if since, err = backup.MadeAt(args[0]); err != nil {
			return fmt.Errorf("give a backup's file or a time such as 2026-12-26T08:00:00Z: %w", err)
		}
	}
	if err := checkDatabase(cfg); err != nil {
		return err
	}
	copies, err := backup.HostCopies(context.Background(), backup.Target{Database: cfg.Database}, cfg.PublicURL, since)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(struct {
		Since  time.Time           `json:"since"`
		Copies []sqlstore.HostCopy `json:"copies"`
		Note   string              `json:"note"`
	}{since, copies, "nothing was changed; cadenza-server host-copies --help says what to do with each change"})
}
