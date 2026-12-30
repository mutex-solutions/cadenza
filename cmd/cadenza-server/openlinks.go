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
         It records which sign-ins and machines to keep, not their secrets.
         Keep it private like a backup. It only reads.
  check  after the restore: lists, as JSON, the "links" and "accounts" that are
         open again although they were closed when <file> was saved: removed,
         taken down, switched off, expired, or reset. The
         links that show another text than they did then, or don't end when they
         should, are listed as "older". It only reads.
         "access" counts sign-ins, machines, invitations and other credentials
         to close. "invite_stops" counts the addresses that stopped invitations,
         or allowed them again, since the backup. "library" lists copies and
         pages people had turned down or taken out, or that were taken back.
         "shares" lists people, invitations and share links to close or limit.
         "missing_shares" lists access lost with the restore. Nothing adds it
         back. If an invitation is pending again, the person must accept again.
         An old file without Share gives a warning: check it by hand.
  close  after the restore, with the server stopped: removes those links and
         disables those accounts. With --older it also removes the older links.
         It removes people who no longer had access, deletes closed or
         renewed share links, and keeps the lower role and earlier end.
         "people_removed" counts memberships and invitations closed. Pass the
         notices to the owners. It also ends the credentials under "access",
         stops and allows invitations as they were, and takes what "library"
         lists out again.
         If "owner_password" appears, set a fresh one with owner reset-password.
         Run check again: "links", "accounts", "shares", "access", "library" and
         "invite_stops" must be empty, with no warning about an earlier list,
         before restarting.

Run them with the server's settings and as its system user. They don't change
the database schema, so the newer version's program works on an older version's
database. A removed link can't be opened again; its owner shares anew. Delete a
disabled account under Admin → Users if it was deleted before.

Use the same program (v0.3.26 or later) for save, check and close. If the list
cannot check something, save a new one from the later database.
Check account roles, agent permissions, blocks and settings by hand: the docs
list what to look through.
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
			"note": "Keep this file private like a backup. It identifies accounts, including people who left or were removed from shared artifacts, and has the email addresses that want no invitations."})
	case "check":
		out, err := backup.CheckOpen(ctx, t, file)
		return printReopened(out, err, checkNote(out, file))
	case "close":
		out, err := backup.CloseAgain(ctx, t, file, older, now)
		return printReopened(out, err, closeNote(out, older))
	}
	return errors.New(openLinksUsage)
}

func checkNote(out backup.Reopened, file string) string {
	if len(out.Access)+len(out.Links)+len(out.Accounts)+len(out.Older)+len(out.Shares)+len(out.MissingShares)+len(out.Library) > 0 || out.InviteStops != (backup.StopChanges{}) || out.Warning != "" {
		return "nothing was changed; close these with cadenza-server open-links close " + file
	}
	return "nothing was changed; nothing left to close"
}

func closeNote(out backup.Reopened, older bool) string {
	note := `closed: "links", "accounts"`
	if out.Access != nil {
		note += `, "access"`
	}
	if len(out.Library) > 0 {
		note += `, "library"`
	}
	if out.InviteStops != (backup.StopChanges{}) {
		note += `, "invite_stops"`
	}
	if older {
		note += `, "older"`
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
