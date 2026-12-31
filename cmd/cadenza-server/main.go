package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	// The time zone database is built in: a host may have none, or only the
	// new names, while browsers still report old ones such as Asia/Saigon.
	_ "time/tzdata"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/updatecheck"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/selfupdate"
)

// Version is set at build time with -ldflags "-X main.Version=…".
var Version = "dev"

//nolint:gosec // the postgres URL is a placeholder in help text, not a credential
const usage = `cadenza-server: the Cadenza server.

Usage:
  cadenza-server [serve]                 run the server (default)
  cadenza-server address [--wait N]      print the running server's addresses, the setup token
                                         while it has no owner, and the QR code for your phone
  cadenza-server keys rewrap FILE|renew NAME   change a server key while stopped (see keys --help)
  cadenza-server backup <file>           write a backup of the database (and files on disk) to <file>; safe while serving
  cadenza-server restore <file> [--force]
                                         restore a backup into this configuration; stop the server first
  cadenza-server open-links save|check|close <file>
                                         save who has access, then check or close links, accounts and access
                                         to shared artifacts after a restore (see open-links --help)
  cadenza-server host-copies <backup|time>
                                         before a restore: list what was shared, changed or removed on other
                                         servers since that backup; reads only
  cadenza-server owner reset-password    set the owner password (reads it from stdin); stop the server first
                                         signs out all owner devices and agents, unpairs computers,
                                         cancels recovery codes and keeps passkeys
  cadenza-server owner remove-passkeys   remove the owner's passkeys when they are lost, and say how the owner
                                         signs in now; stop the server first
  cadenza-server device list | approve <code> | deny <code>
                                         Local mode: list, approve or deny phones and browsers
                                         asking to connect (run on the server, while it serves, with
                                         its CADENZA_DATA_DIR and CADENZA_ADDR; see device --help)
  cadenza-server export <artifact-id> <file.cadenza> [--name <sender>]
                                         save an artifact as a signed .cadenza file; whoever receives it can pass it on;
                                         stop the server first
  cadenza-server open <file.cadenza> [--accept] [--again]
                                         open a .cadenza file read-only; from someone new, shows the sender until --accept;
                                         one you already have is added again only with --again; stop the server first
  cadenza-server unused-files            list the stored files nothing uses, and why; reads only, deletes nothing
  cadenza-server health                  exit 0 when this machine's running server answers /healthz
  cadenza-server upgrade [--check] [--version V]
                                         replace this binary with the latest release (signature and checksum checked)
                                         and restart its service; Homebrew and Docker installs get their commands
  cadenza-server update-check            show what the daily update check sends; sends nothing itself
  cadenza-server version [--schema]      print the version, or the database schemas it has

Console commands use the installer settings in ~/.config/cadenza-server/env
unless you set CADENZA_DATA_DIR or CADENZA_DATABASE or have a database in ./data.
Configuration comes from CADENZA_* environment variables, e.g.
  CADENZA_PUBLIC_URL=https://cadenza.example.com
  CADENZA_DATABASE=postgres://user:pass@db/cadenza   (default: sqlite in CADENZA_DATA_DIR)
  CADENZA_S3_BUCKET, CADENZA_S3_ENDPOINT, …           (default: files on local disk, trial mode)
See docs/reference/configuration.md for the full list.
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "cadenza-server:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		args = []string{"serve"}
	}
	cmd := args[0]
	if printsOnly(cmd, args[1:]) {
		return nil
	}
	switch cmd {
	case "upgrade":
		return upgradeCommand(args[1:])
	case "keys", "serve", "address", "owner", "backup", "restore", "open-links", "host-copies", "device", "export", "open", "unused-files", "health":
	default:
		return fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
	}
	if help, ok := commandHelp[cmd]; ok && wantsHelp(args[1:]) {
		fmt.Print(help)
		return nil
	}
	if (cmd == "serve" || cmd == "health") && len(args) > 1 {
		return fmt.Errorf("%s takes no arguments, got %q\n\n%s", cmd, strings.Join(args[1:], " "), commandHelp[cmd])
	}
	cfg, err := loadConfig(cmd)
	if err != nil {
		return err
	}
	if cmd == "address" {
		// A server not started yet gets its port now, so the addresses printed hold.
		if err := cfg.FirstListen(); err != nil {
			return err
		}
	}
	if cmd != "serve" {
		cfg.SavedListen()
		return runTool(cfg, cmd, args[1:])
	}
	return serve(cfg)
}

// printsOnly runs the commands that need no settings and only print.
func printsOnly(cmd string, args []string) bool {
	switch cmd {
	case "version", "--version", "-v":
		if schemas, err := databaseSchemas(); err == nil && slices.Equal(args, []string{"--schema"}) {
			fmt.Println(schemas)
		} else {
			fmt.Println("cadenza-server", Version)
		}
	case "help", "--help", "-h":
		fmt.Print(usage)
	case "update-check":
		updatecheck.Describe(os.Stdout, Version)
	default:
		return false
	}
	return true
}

// serve runs the server until it is told to stop.
func serve(cfg app.Config) error {
	note, err := cfg.ResolveListen()
	if err != nil {
		return err
	}
	if note != "" {
		fmt.Fprintln(os.Stderr, "cadenza-server: "+note)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Code without a logger of its own writes to the same log.
	log := cfg.Logger(os.Stderr)
	slog.SetLogLoggerLevel(slog.LevelWarn)
	slog.SetDefault(log)
	s, err := app.New(ctx, cfg, Version, log)
	if err != nil {
		if dataFolderError(cfg, err) {
			return fmt.Errorf("check that the data and database folders are writable by the account running Cadenza: %w", err)
		}
		return err
	}
	defer s.Close()
	s.ShowBanner(os.Stdout)
	return s.Run(ctx)
}

// dataFolderError excludes permission errors elsewhere, such as a key file.
func dataFolderError(cfg app.Config, err error) bool {
	var path *os.PathError
	if !errors.As(err, &path) {
		return false
	}
	if path.Op == "mkdir" && (errors.Is(err, os.ErrExist) || errors.Is(err, syscall.ENOTDIR)) {
		return true
	}
	if !errors.Is(err, os.ErrPermission) {
		return false
	}
	if path.Op == "mkdir" || cfg.Database == "sqlite:"+path.Path {
		return true
	}
	rel, err := filepath.Rel(cfg.DataDir, path.Path)
	return err == nil && filepath.IsLocal(rel)
}

// loadConfig reads the environment and notes whether this is a container.
func loadConfig(cmd string) (app.Config, error) {
	getenv := os.Getenv
	if cmd != "serve" {
		var err error
		getenv, err = consoleEnv()
		if err != nil {
			return app.Config{}, err
		}
	}
	cfg, err := app.LoadConfig(getenv)
	if err != nil {
		return cfg, err
	}
	if cmd != "serve" && getenv("CADENZA_LOG_LEVEL") == "" {
		cfg.LogLevel = "warn" // a command prints its answer, not the start-up log
	}
	exe, _ := os.Executable()
	if inContainer(exe) {
		cfg.InContainer()
	}
	if cfg.InstallMethod == "" {
		cfg.InstallMethod = installMethod(exe, inContainer(exe))
	}
	return cfg, nil
}

// installMethod is how this server was installed, for the update check: as
// far as the place of the program tells, else unknown.
func installMethod(exe string, container bool) string {
	target, err := filepath.EvalSymlinks(exe)
	if err != nil {
		target = exe
	}
	m, managed := selfupdate.ManagedBy(target, "cadenza-server")
	switch {
	case m.Name == "Homebrew":
		return "homebrew"
	case exe == "" || container || managed:
		return "unknown"
	}
	return "binary"
}

func runTool(cfg app.Config, cmd string, args []string) error {
	switch cmd {
	case "address":
		return runAddress(context.Background(), cfg, args, os.Stdout, httpVersion)
	case "owner":
		return runOwner(cfg, args, os.Stdin, os.Stdout)
	case "keys":
		return runKeys(cfg, args)
	case "backup":
		return runBackup(cfg, args)
	case "restore":
		return runRestore(cfg, args)
	case "open-links":
		return runOpenLinks(cfg, args)
	case "host-copies":
		return runHostCopies(cfg, args)
	case "device":
		return runDevice(cfg, args, os.Stdout)
	case "export":
		return runExport(cfg, args)
	case "open":
		return runOpen(cfg, args)
	case "unused-files":
		return runUnusedFiles(cfg, args)
	case "health":
		return runHealth(context.Background(), cfg.Addr)
	}
	return fmt.Errorf("unknown command %q", cmd)
}

// commandHelp is each command's --help (device has its own, with the
// list of codes).
var commandHelp = map[string]string{
	"serve": `usage: cadenza-server [serve]

Runs the server until it is stopped. This is what cadenza-server does without
a command. Settings come from the environment (CADENZA_DATA_DIR, CADENZA_ADDR
and others).
`,
	"health": `usage: cadenza-server health

Exits with 0 when this machine's running server answers /healthz, else with 1.
Run it with the same settings as the server.
`,
	"address": addressHelp,
	"keys":    keyHelp,
	"backup": `usage: cadenza-server backup <file>

Writes the database and, with files on disk, the files into one archive. Run it
with the same CADENZA_DATA_DIR and CADENZA_DATABASE as the server; it can run
while the server serves. Files in S3 are not in the archive: back the bucket up
on its own.

The archive is read back and checked before the command succeeds. If that
fails, or you stop the command, no backup file is left.

With Postgres, keep your own tables in another schema than Cadenza's: a backup
is refused when there are others, because no restore would accept it.

Restore a backup of more than 300,000 files with v0.3.8 or later: versions
before stop reading it.
`,
	"restore": `usage: cadenza-server restore <file> [--force]

Replaces this server's database (and files on disk) with a backup. Stop the
server first. --force restores over a database that already has data.

With --force the stored files that are already there are checked. A damaged one
is replaced with the backup's. One that is not in the backup is moved to
blobs/damaged-before-restore in the data folder, and the answer names it.
The backup may be of any size that fits on the disk.

If a restore is cut off, by a power cut for example, or fails halfway, the
server doesn't start and no backup is made. Run the restore again with --force:
the backup file is unharmed.

Before restoring, save who can open shared artifacts, links and accounts with
cadenza-server open-links save <file>. Keep the file private. See
cadenza-server open-links --help before you let people in. Copies on other
servers stay as they are there: run cadenza-server host-copies first.
`,
	"host-copies": hostCopiesHelp,
	"open-links":  openLinksHelp,
	"owner":       ownerHelp,
	"unused-files": `usage: cadenza-server unused-files

Lists the stored files nothing uses, as JSON: what a cleanup would delete, and
why. It only reads the database and the file storage and deletes nothing. Run
it with the same settings and as the same system user as the server; it can run
while the server serves.

A file is left out when its hash stands anywhere in the database, except in
reports, or when it was stored, uploaded or posted in the last 7 days. Those
days don't count from its last use: an older file dropped from a draft a moment
ago is listed. What can't be read, or isn't there, ends the command without a
list. Each line has a reason:
  record   an account has the file on record and nothing names it
  upload   an upload was started and the file was never used
  bytes    bytes in storage that no account has on record
  staged   a spare copy of an upload that was never finished
"at_risk" names files that are marked for deletion although something names
them; the server keeps them. If another server keeps files in the same bucket
or folder, its files show up as "bytes" or "upload" here: they are in use there.
`,
	"export": `usage: cadenza-server export <artifact-id> <file.cadenza> [--name <sender>]

Writes one artifact as a .cadenza file, named as sent by <sender>. Stop the
server first: the command refuses while it runs.
`,
	"open": `usage: cadenza-server open <file.cadenza> [--accept] [--again]

Adds a .cadenza file to the owner's library. A file from a sender new to you
is refused until you check who sent it and run again with --accept. For a file
of an artifact you already have it names that one; --again adds another copy.
Stop the server first: the command refuses while it runs.
`,
}

func resetPassword(cfg app.Config, args []string, stdin io.Reader) error {
	if len(args) < 1 || args[0] != "reset-password" {
		return fmt.Errorf("usage: cadenza-server owner reset-password")
	}
	if err := checkDatabase(cfg); err != nil {
		return err
	}
	fmt.Fprint(os.Stderr, "New owner password: ")
	pw, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && pw == "" {
		return fmt.Errorf("read password: %w", err)
	}
	err = withOwner(cfg, func(ctx context.Context, s *app.Server, _ kernel.OwnerID) error {
		return s.ResetPassword(ctx, strings.TrimRight(pw, "\r\n"))
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Owner password set. An owner set up by email (CADENZA_OWNER_EMAIL) can use it only while passwords are on in Settings → Server admin → Sign-up and sign-in, together with a passkey.")
	return nil
}

// checkDatabase fails when there is no SQLite database to work on, before a
// command makes a data folder where no server is.
func checkDatabase(cfg app.Config) error {
	path, ok := strings.CutPrefix(cfg.Database, "sqlite:")
	if !ok {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("no server's data here; check the server's CADENZA_DATA_DIR and CADENZA_DATABASE: %w", err)
	}
	if info.Size() == 0 {
		return fmt.Errorf("empty database: check the server's CADENZA_DATA_DIR and CADENZA_DATABASE")
	}
	return nil
}

// target is the configured server as backup and restore see it.
func target(cfg app.Config) (backup.Target, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return backup.Target{}, fmt.Errorf("create the data folder: %w", err)
	}
	return backup.Target{KeyFingerprint: cfg.KeyFingerprint(), Database: cfg.Database, BlobDir: cfg.BlobDir(), WorkDir: cfg.DataDir}, nil
}

func runBackup(cfg app.Config, args []string) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("usage: cadenza-server backup <file>")
	}
	if err := checkDatabase(cfg); err != nil {
		return err
	}
	t, err := target(cfg)
	if err != nil {
		return err
	}
	ctx, stop := untilStopped()
	defer stop()
	m, err := backup.Create(ctx, t, args[0], Version)
	if err != nil && ctx.Err() != nil {
		return fmt.Errorf("the backup was stopped: %w", err)
	}
	if err != nil {
		return err
	}
	if m.SecretsWrapped {
		fmt.Fprintln(os.Stderr, keepKey(cfg.KeyPlace()))
	}
	return report(map[string]any{"backup": args[0], "secrets_wrapped": m.SecretsWrapped, "key_fingerprint": m.KeyFingerprint, "engine": m.Engine, "schema_version": m.SchemaVersion, "files": m.Files,
		"storage": m.Storage, "note": storageNote(m.Storage)})
}

// keepKey is what a backup says about the key it needs, which is at place.
func keepKey(place string) string {
	if place != "" {
		place = ", which is not in it: " + place
	}
	return "This backup can't be restored without the server key" + place + "\nKeep a copy of the key in a private place, apart from your backups."
}

// untilStopped ends its context when the command is told to stop, so that it
// can clean up first. Told a second time, it ends at once.
func untilStopped() (context.Context, context.CancelFunc) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(ctx, stop)
	return ctx, stop
}

func runRestore(cfg app.Config, args []string) error {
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
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%q ended early; use a complete copy of the backup (%w)", file, err)
	}
	if err != nil {
		return err
	}
	answer := map[string]any{"restored": file, "replaced_database_kept_as": m.KeptAside, "made_by": m.CadenzaVersion, "created_at": m.CreatedAt, "engine": m.Engine,
		"files": m.Files, "note": storageNote(m.Storage), "before_you_start_the_server": "a restore can let people back into shared artifacts and reopen links and accounts; " +
			"run cadenza-server open-links check and close with the private list saved before restoring: " + goBackDoc}
	if len(m.MovedAside) > 0 {
		answer["damaged_files_moved_to"] = m.MovedAside
	}
	return report(answer)
}

// goBackDoc has the steps for going back to a backup.
const goBackDoc = "https://mutex.solutions/docs/cadenza/reference/server-commands/#go-back-to-an-earlier-version"

// storageNote reminds S3 users that the bucket has its own backup.
func storageNote(storage string) string {
	if storage == backup.StorageS3 {
		return "files are in S3 and not in this backup; back the bucket up on its own (https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/)"
	}
	return ""
}

func report(v map[string]any) error {
	for _, k := range []string{"note", "replaced_database_kept_as"} {
		if v[k] == "" {
			delete(v, k)
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
