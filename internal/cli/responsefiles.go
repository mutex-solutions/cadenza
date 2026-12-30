// Saving the files your human sent with an answer: under which name, and which
// paths are this program's own.

package cli

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// instructionFiles are the names, in lower case, that agents take as their
// instructions when they work in or read from a folder.
var instructionFiles = map[string]bool{
	"claude.md": true, "claude.local.md": true, "agents.md": true, "agents.override.md": true,
	"gemini.md": true, ".cursorrules": true, ".mcp.json": true,
}

// takenAsInstructions reports whether agents take a file of that name as their
// instructions. Windows drops dots and spaces at the end of a name, and what
// follows a colon names a part of the same file.
func takenAsInstructions(name string) bool {
	name, _, _ = strings.Cut(name, ":")
	return instructionFiles[strings.ToLower(strings.TrimRight(name, ". "))]
}

// uniqueName keeps two files with the same name in one folder apart, so a
// later file never overwrites an earlier one the agent was told to read. A name
// is on one line, and one that agents take as instructions gets "sent-" before
// it: a file somebody sent is there to be looked at. used holds the names
// taken, each with the next number to try for another file of that name.
func uniqueName(name string, used map[string]int) string {
	base := path.Base(strings.ReplaceAll(name, "\\", "/"))
	if base == "." || base == ".." || base == "/" || base == "" {
		base = "file"
	}
	base = media.NameOnOneLine(base)
	if takenAsInstructions(base) {
		base = "sent-" + base
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	out, key := base, strings.ToLower(base)
	for n := max(used[key], 2); used[strings.ToLower(out)] > 0; n++ {
		out = fmt.Sprintf("%s-%d%s", stem, n, ext)
		used[key] = n + 1
	}
	used[strings.ToLower(out)] = max(used[strings.ToLower(out)], 1)
	return out
}

// saveResponseFiles downloads every file of a response under
// .cadenza/responses/<id>/, trying each one even if another fails. Local
// write errors and transient download errors are returned together; callers
// can tell them apart with kernel.Is(err, kernel.KindUnavailable). A file that
// is tooBig is returned alone: nothing of the reply is asked for again then.
func (c *client) saveResponseFiles(ctx context.Context, r *spec.Response) error {
	forgetPaths(r)
	_, err := c.saveMissingFiles(ctx, r)
	return err
}

// downloadFile saves the file ref names from a link the server gave to dir/name
// and returns the path. A proxy may answer with something else and 200: that is
// not the file, so nothing is kept and the file counts as not there yet.
func (c *client) downloadFile(ctx context.Context, ref media.FileRef, link, dir, name string) (downloaded, error) {
	if err := c.checkFileLink(ctx, link); err != nil {
		return downloaded{}, err
	}
	limit := c.a.maxDownload()
	if ref.Size > limit {
		return downloaded{}, errTooBig(name, ref.Size, limit)
	}
	p, err := c.a.download(ctx, link, dir, name, ref.SHA256)
	if big, ok := errors.AsType[*tooBig](err); ok && ref.Size > 0 { // the file itself is smaller
		return downloaded{}, &tooBig{big.err.WithFix("check that no proxy answers in place of %s, then run the same command again", c.server)}
	}
	if other, ok := errors.AsType[*otherBytes](err); ok {
		return downloaded{}, other.from(c.server)
	}
	return p, err
}

// otherBytes says that what came is not the file that was asked for.
type otherBytes struct {
	name string
	n    int64
}

func (o *otherBytes) Error() string { return "what came as " + o.name + " is not that file" }

// from is o as the agent hears it. Nothing at all comes from a server or a
// proxy that is stopping, anything else is a page as for other calls.
func (o *otherBytes) from(server string) error {
	err := kernel.Unavailable("%s; it was not saved", o.Error()).
		WithFix("run the same command again in a moment; if it stays so, check that no proxy answers in place of %s", server)
	if o.n == 0 {
		return err
	}
	return &foreignAnswer{server, err}
}

// removeTakenBack removes the saved files of reply id if the server says that
// it is gone, and reports whether that is settled. One from before it could be
// asked for a reply's files doesn't say, and they stay.
func (c *client) removeTakenBack(ctx context.Context, id string, files []spec.ResponseFile) (settled bool) {
	if !slices.ContainsFunc(files, func(f spec.ResponseFile) bool { return f.Path != "" }) {
		return true
	}
	err := c.call(ctx, "files", map[string]string{"id": id}, nil, nil, nil)
	if !kernel.Is(err, kernel.KindNotFound) {
		return !away(err)
	}
	v, err := c.version(ctx)
	if err == nil && slices.Contains(v.Features, spec.FeatureReplyFiles) {
		c.a.removeSaved(files)
	}
	return !away(err)
}

// removeSaved removes the files this command saved, and their folder once it
// is empty. One that somebody changed since stays, and so does one without a
// hash, of which that can't be told.
func (a *App) removeSaved(files []spec.ResponseFile) {
	for _, f := range files {
		if f.Path == "" || f.SHA256 == "" {
			continue
		}
		p := a.abs(f.Path)
		if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() || hashOf(p) != f.SHA256 {
			continue
		}
		if err := os.Remove(p); err != nil {
			a.tell("cadenza: could not remove %s, a file of an answer that was taken back: %v\n", p, err)
			continue
		}
		_ = os.Remove(filepath.Dir(p)) // refused while anything is in it
	}
}

// hashOf is the SHA-256 of the file at path, "" when it can't be read.
func hashOf(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return ""
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// forgetPaths empties the paths of a response as the server gave it: only this
// program knows where it saved a file, and it opens what a path names.
func forgetPaths(r *spec.Response) {
	for i := range r.Files {
		r.Files[i].Path = ""
	}
}

// saveMissingFiles is saveResponseFiles for a response some of whose files this
// program has saved already: they keep their paths. Only newly created files
// are returned for cleanup, even when another download fails.
func (c *client) saveMissingFiles(ctx context.Context, r *spec.Response) ([]spec.ResponseFile, error) {
	downloadable := false
	for i := range r.Files {
		if r.Files[i].URL != "" {
			downloadable = true
			break
		}
	}
	if !downloadable {
		return nil, nil
	}
	dir, err := c.a.responseDir(r.ID)
	if err != nil {
		return nil, err
	}
	var created []spec.ResponseFile
	used := map[string]int{}
	var local, transient []error
	var large error
	for i := range r.Files {
		f := &r.Files[i]
		name := uniqueName(f.Name, used) // also for one saved before, which keeps its name
		if f.URL == "" {
			continue
		}
		p, err := c.downloadFile(ctx, f.FileRef, f.URL, dir, name)
		if err != nil {
			if big, ok := errors.AsType[*tooBig](err); ok {
				if f.Size == 0 || f.Size > c.a.maxDownload() { // what your human sent is too large
					big.err = big.err.WithFix("ask your human to send a smaller file; they can take an answer back until you have picked it up")
				}
				large = cmp.Or(large, err)
			} else if kernel.Is(err, kernel.KindUnavailable) {
				transient = append(transient, err)
			} else {
				local = append(local, err)
			}
			continue
		}
		f.Path, f.URL = p.path, ""
		if p.created {
			created = append(created, *f)
		}
	}
	if large != nil {
		return created, large
	}
	errs := append(append([]error{}, transient...), local...)
	return created, errors.Join(errs...)
}
