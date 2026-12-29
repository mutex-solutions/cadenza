// Saving the files your human sent with an answer: under which name, and which
// paths are this program's own.

package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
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
// it: a file somebody sent is there to be looked at.
func uniqueName(name string, used map[string]bool) string {
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if base == "." || base == ".." || base == "/" || base == "" {
		base = "file"
	}
	base = media.NameOnOneLine(base)
	if takenAsInstructions(base) {
		base = "sent-" + base
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	out := base
	for n := 2; used[strings.ToLower(out)]; n++ {
		out = fmt.Sprintf("%s-%d%s", stem, n, ext)
	}
	used[strings.ToLower(out)] = true
	return out
}

// saveResponseFiles downloads every file of a response under
// .cadenza/responses/<id>/, trying each one even if another fails. Local
// write errors and transient download errors are returned together; callers
// can tell them apart with kernel.Is(err, kernel.KindUnavailable).
func (c *client) saveResponseFiles(ctx context.Context, r *spec.Response) error {
	forgetPaths(r)
	return c.saveMissingFiles(ctx, r)
}

// forgetPaths empties the paths of a response as the server gave it: only this
// program knows where it saved a file, and it opens what a path names.
func forgetPaths(r *spec.Response) {
	for i := range r.Files {
		r.Files[i].Path = ""
	}
}

// saveMissingFiles is saveResponseFiles for a response some of whose files this
// program has saved already: they keep their paths.
func (c *client) saveMissingFiles(ctx context.Context, r *spec.Response) error {
	downloadable := false
	for i := range r.Files {
		if r.Files[i].URL != "" {
			downloadable = true
			break
		}
	}
	if !downloadable {
		return nil
	}
	dir, err := c.a.responseDir(r.ID)
	if err != nil {
		return err
	}
	used := map[string]bool{}
	var local, transient []error
	for i := range r.Files {
		f := &r.Files[i]
		name := uniqueName(f.Name, used) // also for one saved before, which keeps its name
		if f.URL == "" {
			continue
		}
		p, err := c.download(ctx, f.URL, dir, name)
		if err != nil {
			if kernel.Is(err, kernel.KindUnavailable) {
				transient = append(transient, err)
			} else {
				local = append(local, err)
			}
			continue
		}
		f.Path, f.URL = p, ""
	}
	errs := append(append([]error{}, transient...), local...)
	return errors.Join(errs...)
}
