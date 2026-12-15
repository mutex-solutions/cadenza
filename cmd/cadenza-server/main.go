// Command cadenza-server runs the Cadenza server: the API, the web app,
// notifications and MCP for cloud agents. Configuration is read from
// CADENZA_* environment variables; see docs/self-hosting.md.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/mutex-solutions/cadenza/internal/adapters/server"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
)

// Version is set at build time with -ldflags "-X main.Version=…".
var Version = "dev"

//nolint:gosec // the postgres URL is a placeholder in help text, not a credential
const usage = `cadenza-server: the Cadenza server.

Usage:
  cadenza-server [serve]                 run the server (default)
  cadenza-server backup <file>           write a backup of the database (and files on disk) to <file>; safe while serving
  cadenza-server restore <file> [--force]
                                         restore a backup into this configuration; stop the server first
  cadenza-server owner reset-password    set the owner password (reads it from stdin)
  cadenza-server device list | approve <code> | deny <code>
                                         Local mode: list, approve or deny phones and browsers
                                         asking to connect (run on the server, while it serves)
  cadenza-server export <artifact-id> <file.cadenza> [--name <sender>]
                                         save an artifact as a signed .cadenza file; whoever receives it can pass it on
  cadenza-server open <file.cadenza> [--accept]
                                         open a .cadenza file read-only; from someone new, shows the sender until --accept
  cadenza-server version                 print the version

Configuration comes from CADENZA_* environment variables, e.g.
  CADENZA_PUBLIC_URL=https://cadenza.example.com
  CADENZA_DATABASE=postgres://user:pass@db/cadenza   (default: sqlite in CADENZA_DATA_DIR)
  CADENZA_S3_BUCKET, CADENZA_S3_ENDPOINT, …           (default: files on local disk, trial mode)
See docs/self-hosting.md for the full list.
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "cadenza-server:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "version", "--version", "-v":
		fmt.Println("cadenza-server", Version)
		return nil
	case "help", "--help", "-h":
		fmt.Print(usage)
		return nil
	case "serve", "owner", "backup", "restore", "device", "export", "open":
	default:
		return fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
	}
	cfg, err := server.LoadConfig(os.Getenv)
	if err != nil {
		return err
	}
	switch cmd {
	case "owner":
		return resetPassword(cfg, args[1:])
	case "backup":
		return runBackup(cfg, args[1:])
	case "restore":
		return runRestore(cfg, args[1:])
	case "device":
		return runDevice(cfg, args[1:])
	case "export":
		return runExport(cfg, args[1:])
	case "open":
		return runOpen(cfg, args[1:])
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s, err := server.New(ctx, cfg, Version, cfg.Logger(os.Stderr))
	if err != nil {
		return err
	}
	defer s.Close()
	return s.Run(ctx)
}

func resetPassword(cfg server.Config, args []string) error {
	if len(args) < 1 || args[0] != "reset-password" {
		return fmt.Errorf("usage: cadenza-server owner reset-password")
	}
	fmt.Fprint(os.Stderr, "New owner password: ")
	pw, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && pw == "" {
		return fmt.Errorf("read password: %w", err)
	}
	ctx := context.Background()
	s, err := server.New(ctx, cfg, Version, cfg.Logger(os.Stderr))
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.ResetPassword(ctx, strings.TrimRight(pw, "\r\n")); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Owner password set.")
	return nil
}

// target is the configured server as backup and restore see it.
func target(cfg server.Config) (backup.Target, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return backup.Target{}, fmt.Errorf("create the data folder: %w", err)
	}
	return backup.Target{Database: cfg.Database, BlobDir: cfg.BlobDir(), WorkDir: cfg.DataDir}, nil
}

func runBackup(cfg server.Config, args []string) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("usage: cadenza-server backup <file>")
	}
	t, err := target(cfg)
	if err != nil {
		return err
	}
	m, err := backup.Create(context.Background(), t, args[0], Version)
	if err != nil {
		return err
	}
	return report(map[string]any{"backup": args[0], "engine": m.Engine, "schema_version": m.SchemaVersion, "files": m.Files,
		"storage": m.Storage, "note": storageNote(m.Storage)})
}

func runRestore(cfg server.Config, args []string) error {
	var file string
	force := false
	for _, a := range args {
		switch {
		case a == "--force":
			force = true
		case file == "" && !strings.HasPrefix(a, "-"):
			file = a
		default:
			return fmt.Errorf("usage: cadenza-server restore <file> [--force]")
		}
	}
	if file == "" {
		return fmt.Errorf("usage: cadenza-server restore <file> [--force]")
	}
	t, err := target(cfg)
	if err != nil {
		return err
	}
	m, err := backup.Restore(context.Background(), t, file, force)
	if err != nil {
		return err
	}
	return report(map[string]any{"restored": file, "made_by": m.CadenzaVersion, "created_at": m.CreatedAt, "engine": m.Engine,
		"files": m.Files, "note": storageNote(m.Storage)})
}

// storageNote reminds S3 users that the bucket has its own backup.
func storageNote(storage string) string {
	if storage == backup.StorageS3 {
		return "files are in S3 and not in this backup; back the bucket up on its own (docs/self-hosting.md)"
	}
	return ""
}

func report(v map[string]any) error {
	if v["note"] == "" {
		delete(v, "note")
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
