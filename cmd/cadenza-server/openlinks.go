package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const openLinksHelp = `usage: cadenza-server open-links save <file>
       cadenza-server open-links check <file>
       cadenza-server open-links close <file> [--older]

A backup can let people back in and bring back closed links and accounts.
These commands close them again before anybody can open them:

  save   before the restore: writes open links, accounts and access to shared
         artifacts to <file>, including people who left or were removed.
         Keep it private like a backup. It only reads.
  check  after the restore: lists, as JSON, the "links" and "accounts" that are
         open again although they were closed when <file> was saved: removed,
         taken down, switched off, ended, or replaced by a new address. The
         links that show another text than they did then, or don't end when they
         should, are listed as "older". It only reads.
         "shares" lists people, invitations and share links to close or limit.
         "missing_shares" lists access lost with the restore. Nothing adds it
         back. If an invitation is pending again, the person must accept again.
         An old file without Share gives a warning: check it by hand.
  close  after the restore, with the server stopped: removes those links and
         disables those accounts. With --older it also removes the older links.
         It removes people who no longer had access, deletes closed or
         renewed share links, and keeps the lower role and earlier end.
         "people_removed" counts memberships and invitations closed. Pass the
         notices to the owners. Run check again before restarting.

Run them with the server's settings and as its system user. They don't change
the database schema, so the newer version's program works on an older version's
database. A removed link can't be opened again; its owner shares anew. Delete a
disabled account under Admin → Users if it was deleted before.

Not covered, so look at them yourself: earlier passwords and removed passkeys
work again, signed-out devices, removed computers and ended agent sessions are
back, and so are withdrawn server invites, earlier account roles, permissions
and blocks.
`

const openLinksUsage = "usage: cadenza-server open-links save|check|close <file> [--older]"

// runOpenLinks saves which links are open, and lists or closes the ones a
// restore opened again.
func runOpenLinks(cfg app.Config, args []string) error {
	older := slices.Contains(args, "--older")
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--older" })
	if len(args) != 2 || strings.HasPrefix(args[1], "-") || older && args[0] != "close" ||
		!slices.Contains([]string{"save", "check", "close"}, args[0]) {
		return errors.New(openLinksUsage)
	}
	if err := checkDatabase(cfg); err != nil {
		return err
	}
	t, err := target(cfg)
	if err != nil {
		return err
	}
	ctx, now, file := context.Background(), kernel.SystemClock{}.Now(), args[1]
	switch args[0] {
	case "save":
		links, accounts, err := backup.SaveOpen(ctx, t, file, now)
		if err != nil {
			return err
		}
		return report(map[string]any{"saved": file, "open_links": links, "active_accounts": accounts,
			"note": "Keep this file private like a backup. It identifies accounts, including people who left or were removed from shared artifacts."})
	case "check":
		out, err := backup.CheckOpen(ctx, t, file)
		return printReopened(out, err, "nothing was changed; close these with cadenza-server open-links close "+file)
	case "close":
		out, err := backup.CloseAgain(ctx, t, file, older, now)
		return printReopened(out, err, closeNote(out, older))
	}
	return errors.New(openLinksUsage)
}

func closeNote(out backup.Reopened, older bool) string {
	note := `closed: "links" and "accounts"`
	if older {
		note += ` and "older"`
	} else if len(out.Older) > 0 {
		note += `; the "older" links still open, with the text of the backup: --older removes them`
	}
	if len(out.Shares)+len(out.MissingShares) > 0 {
		note += `; tell the owners about the changes under "shares" and the access lost under "missing_shares"`
	}
	return note
}

func printReopened(out backup.Reopened, err error, note string) error {
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(struct {
		backup.Reopened
		Note string `json:"note"`
	}{out, note})
}
