package backup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Restored is what a restore put in place.
type Restored struct {
	Manifest
	// MovedAside are the files a forced restore took out of the file storage
	// because they were damaged and not in the backup, at their new paths.
	MovedAside []string
}

// Restore puts the backup in file into t. Every entry is checked against
// the manifest before anything is written; the database must be empty (or
// force given) and its server stopped, which it stays until the files are in
// place too; the schema is then migrated to this release. Files are copied
// into t.BlobDir when the backup has them, also over a file there whose bytes
// no longer match its name. A forced restore moves the other damaged files
// there aside: the restored database has no use for them, and they would stop
// every later backup. From its first change until everything is in place the
// database is marked as unfinished, so a restore that is cut off or fails
// leaves nothing that a server starts on or a backup is made of.
func Restore(ctx context.Context, t Target, file string, force bool) (Restored, error) {
	return restore(ctx, t, file, force, nil, platformSync())
}

// restore is Restore with reached told each step that is done; tests use it
// to look at that moment or to end there. Production passes nil for reached.
func restore(ctx context.Context, t Target, file string, force bool, reached func(step string), flush restoreSync) (Restored, error) {
	total, database, err := measure(file)
	if err != nil {
		return Restored{}, err
	}
	free, freeErr := freeBytes(t.WorkDir)
	if err := checkSpace(total, database, free, freeErr); err != nil {
		return Restored{}, err
	}
	work, err := os.MkdirTemp(t.WorkDir, ".cadenza-restore-*")
	if err != nil {
		return Restored{}, fmt.Errorf("make a work folder: %w", err)
	}
	defer os.RemoveAll(work)
	m, err := extract(ctx, file, work, defaultLimits)
	if err != nil {
		return Restored{}, err
	}
	out := Restored{Manifest: m}
	if err := fits(m, t, force); err != nil {
		return out, err
	}
	files := func() error {
		var err error
		if out.MovedAside, err = restoreFiles(filepath.Join(work, "files", "sha256"), t.BlobDir, m, force, flush); err != nil {
			return fmt.Errorf("the database is restored but its files are not all in place; the server doesn't start until they are: fix this and restore again with --force: %w", err)
		}
		return nil
	}
	engine, db := t.engine()
	if engine == "sqlite" {
		out.KeptAside, err = sqlite.Restore(ctx, filepath.Join(work, filepath.FromSlash(sqliteFile)), db, m.SchemaVersion, force, &sqlite.RestoreSteps{Files: files, Reached: reached})
	} else {
		out.KeptAside, err = postgres.Restore(ctx, db, postgres.RestoreInput{Dir: filepath.Join(work, filepath.FromSlash(databaseDir)),
			Tables: m.Tables, SchemaVersion: m.SchemaVersion, Force: force, Files: files, Reached: reached})
	}
	if out.KeptAside != "" {
		out.KeptAside = map[string]string{"sqlite": "sqlite:", "postgres": "search_path="}[engine] + out.KeptAside
	}
	return out, err
}

func restoreKeyError(m Manifest, t Target) error {
	if m.SecretsWrapped && m.KeyFingerprint != "" && t.KeyFingerprint != "" {
		return fmt.Errorf("restore stopped: the server key you supplied does not match this backup; set CADENZA_SECRET_KEY or CADENZA_SECRET_KEY_FILE to use the original key (fingerprint %s)", m.KeyFingerprint)
	}
	return fmt.Errorf("restore stopped: supply CADENZA_SECRET_KEY or CADENZA_SECRET_KEY_FILE (fingerprint %s); without it the server cannot start, sign files, show saved addresses, use company sign-in, publish to other servers or send notifications", m.KeyFingerprint)
}

// fits checks that the backup can go into t before anything is written.
func fits(m Manifest, t Target, force bool) error {
	if m.SecretsWrapped != (m.KeyFingerprint != "") || m.SecretsWrapped && m.KeyFingerprint != t.KeyFingerprint {
		return restoreKeyError(m, t)
	}
	engine, _ := t.engine()
	if m.Engine != engine {
		return kernel.Invalid("this is a %s backup and the server uses %s", m.Engine, engine).
			WithFix("restore it into a server configured with the same database engine")
	}
	if err := m.checkDatabase(); err != nil {
		return err
	}
	latest, err := sqlstore.LatestVersion(engine)
	if err != nil {
		return err
	}
	if m.SchemaVersion > latest {
		return kernel.Invalid("this backup was made by cadenza-server %s, newer than this one", m.CadenzaVersion).
			WithFix("restore it with cadenza-server %s or later", m.CadenzaVersion)
	}
	if m.Files == 0 && !force {
		return nil
	}
	if m.Files > 0 && t.BlobDir == "" {
		return kernel.Invalid("this backup holds %d files from disk storage, and this server keeps files in S3", m.Files).
			WithFix("restore into a server with disk storage (no CADENZA_S3_BUCKET), then copy the files to the bucket")
	}
	if t.BlobDir == "" {
		return nil
	}
	return fitsFiles(t.BlobDir, force)
}
