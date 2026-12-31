package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/filelock"
)

const (
	configLockWait = 5 * time.Second
	// A renewal is one call to the server, so its holder is done by then.
	sessionLockWait = apiCallTimeout + 5*time.Second
)

// lockConfig serialises read-modify-write updates of config.json. The file's
// name differs from the ".config.lock" folder older releases make and may
// have left behind.
func lockConfig(dir string) (unlock func(), err error) {
	unlock, err = waitForLock(nil, filepath.Join(dir, "config.lock"), configLockWait)
	if errors.Is(err, filelock.ErrLocked) {
		return nil, kernel.Conflict("the config directory is busy: another cadenza is updating it").WithFix("try again")
	}
	if errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EROFS) {
		return nil, fmt.Errorf("can't write to %s. Make this config folder writable or set CADENZA_CONFIG_DIR to a writable folder. A sandbox may be blocking writes: %w", dir, err)
	}
	return unlock, err
}

// lockSessionKey lets one command at a time renew a session's key. When
// another one still does after the wait it fails: a second new key would end
// the first. Where nothing can be locked (a read-only folder) the command
// carries on without.
func (a *App) lockSessionKey(ctx context.Context, server, agent, id string) (unlock func(), err error) {
	lock, err := a.sessionLockPath(server, agent, id)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(lock), 0o700)
	}
	if err == nil {
		unlock, err = waitForLock(ctx.Done(), lock, sessionLockWait)
	}
	switch {
	case err == nil:
		return unlock, nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.Is(err, filelock.ErrLocked):
		return nil, kernel.Unavailable("another cadenza command is still getting this session's key from %s", server).WithFix("try again")
	}
	return func() {}, nil
}

// sessionLockPath is the file lockSessionKey locks. It is beside the folder
// of the keys, and stays while the session may be used again.
func (a *App) sessionLockPath(server, agent, id string) (string, error) {
	key, err := a.sessionKeyPath(server, agent, id)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(filepath.Dir(key)), "locks", filepath.Base(key)+".lock"), nil
}

// waitForLock locks the file at path, waiting up to limit while somebody
// else holds it and stop, if any, is open.
func waitForLock(stop <-chan struct{}, path string, limit time.Duration) (unlock func(), err error) {
	return waitForFileLock(stop, limit, func() (*os.File, error) { return filelock.Try(path) })
}

func waitForFileLock(stop <-chan struct{}, limit time.Duration, try func() (*os.File, error)) (func(), error) {
	deadline := time.Now().Add(limit)
	for {
		f, err := try()
		if err == nil {
			return func() { f.Close() }, nil
		}
		if !errors.Is(err, filelock.ErrLocked) || !time.Now().Before(deadline) {
			return nil, err
		}
		select {
		case <-stop:
			return nil, err
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// Where a directory cannot be locked, processes sharing a user cache
// take turns publishing downloads, even across different destinations.
func tryDownloadCacheLock() (*os.File, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(dir, "cadenza")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return filelock.Try(filepath.Join(dir, "downloads.lock"))
}
