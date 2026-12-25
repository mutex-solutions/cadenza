package diskblob

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// Folder is a Store's folder for reading only: it names the files in it and
// changes nothing, so it needs no signing secret.
type Folder string

var _ files.Lister = Folder("")

// ListStored calls fn for every file where the store would look for one,
// through links as the store does. A folder without a sha256 tree holds no
// files; a folder that isn't there, a link to nowhere and anything that can't
// be read are errors.
func (d Folder) ListStored(ctx context.Context, fn func(files.StoredObject) error) error {
	err := d.list(ctx, fn)
	if err != nil && ctx.Err() == nil {
		e := kernel.Unavailable("diskblob: listing files failed")
		e.Err = err
		return e
	}
	return err
}

func (d Folder) list(ctx context.Context, fn func(files.StoredObject) error) error {
	if _, err := os.Stat(string(d)); err != nil {
		return fmt.Errorf("the file storage folder: %w", err)
	}
	root := filepath.Join(string(d), "sha256")
	if info, err := statStored(root); info == nil {
		return err
	}
	shards, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, shard := range shards {
		if len(shard.Name()) != 2 {
			continue // not a folder of the store's
		}
		if err := listShard(ctx, filepath.Join(root, shard.Name()), fn); err != nil {
			return err
		}
	}
	return nil
}

// listShard lists the files whose hashes start with the folder's name.
func listShard(ctx context.Context, dir string, fn func(files.StoredObject) error) error {
	if info, err := statStored(dir); info == nil || !info.IsDir() {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		sha := filepath.Base(dir) + e.Name()
		if !media.ValidSHA256(sha) {
			continue // not a stored file's name
		}
		info, err := statStored(filepath.Join(dir, e.Name()))
		if err = errors.Join(err, ctx.Err()); err != nil {
			return err
		}
		if info == nil || info.IsDir() {
			continue
		}
		if err := fn(files.StoredObject{SHA256: sha, Size: info.Size(), Modified: info.ModTime()}); err != nil {
			return err
		}
	}
	return nil
}

// statStored is os.Stat with nil for a path that isn't there, such as a file
// deleted while listing. A link to nowhere is there, and is an error.
func statStored(path string) (fs.FileInfo, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, gone := os.Lstat(path); errors.Is(gone, fs.ErrNotExist) {
			return nil, nil //nolint:nilnil // nothing there is an answer, not a failure
		}
	}
	return info, err
}
