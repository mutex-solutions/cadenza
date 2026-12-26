package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/app"
)

var keyEffects = map[string]string{ //nolint:gosec // command help, not key material
	"address_key":         "Saved links can no longer be shown. Existing links still open.",
	"blob_signing_secret": "Current disk file and upload links end.",
	"relay_key":           "The push relay sees a new server.",
	"file_signing_seed":   "Earlier exports no longer verify as this server's files.",
	"vapid_private":       "Browsers must subscribe to notifications again.",
	"handle_hash_key":     "The key for reserving former handles was renewed.",
}

const keyHelp = `usage: cadenza-server keys rewrap FILE
       cadenza-server keys renew NAME

Stop the server first. Supply the current key as usual. For rewrap, use a
new file containing 32 random bytes as 64 hexadecimal digits. Keep both
files. After success switch CADENZA_SECRET_KEY_FILE to the new file.

Renew replaces a server key. NAME and what ends:
  address_key          showing saved links (links still open)
  blob_signing_secret  current disk file and upload links
  relay_key            the server's identity at the push relay
  file_signing_seed    verification of old exports as this server's files
  vapid_private        browser notifications until people subscribe again
  handle_hash_key      refused while any former handle is on record
`

func runKeys(cfg app.Config, args []string) error {
	if len(args) != 2 || args[1] == "" {
		return errors.New("usage: cadenza-server keys rewrap FILE or keys renew NAME")
	}
	if err := checkDatabase(cfg); err != nil {
		return err
	}
	if err := cfg.ChangeKeys(context.Background(), args[0], args[1]); err != nil {
		return err
	}
	if args[0] == "rewrap" {
		fmt.Println("Set CADENZA_SECRET_KEY_FILE to the new file before starting. Keep the previous key for older backups.")
	} else {
		fmt.Println(keyEffects[args[1]])
	}
	return nil
}
