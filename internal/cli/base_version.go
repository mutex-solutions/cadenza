package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The version of each artifact an agent session last opened or posted, kept in
// .cadenza/versions/<session>/<id>: agents that share a folder have each seen
// their own. `post --artifact` sends it as the version the post was made
// from, so the server can refuse a post made without seeing what another
// agent added since. It is a hint: a missing or unreadable one is 0, and the
// server then asks to open the artifact first.

// versionFile is where the version of artifact id this session knows is
// kept, "" for an id that is no safe file name.
func (c *client) versionFile(id string) string {
	if !safePathPart(id) {
		return ""
	}
	session, _ := json.Marshal([]string{normalizeServer(c.server), c.sess.Agent, c.sess.ID})
	return filepath.Join(c.a.Cwd, ".cadenza", "versions", kernel.HashSecret(string(session))[:16], id)
}

// knownVersion is the version of the artifact this session last opened or
// posted here, 0 when it doesn't know.
func (c *client) knownVersion(id string) int {
	path := c.versionFile(id)
	if path == "" {
		return 0
	}
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() || fi.Size() > 20 {
		return 0
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	v, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || v < 0 {
		return 0
	}
	return v
}

// rememberVersion notes that this session knows version v of the artifact.
// Failing to is not an error of the command: the next post then says to
// open the artifact first.
func (c *client) rememberVersion(id string, v int) {
	path := c.versionFile(id)
	if path == "" || v < 1 || v <= c.knownVersion(id) {
		return
	}
	dir := filepath.Dir(path)
	if err := ensureDirNoSymlinks(c.a.Cwd, dir); err != nil {
		return
	}
	if fi, err := os.Lstat(path); err == nil && !fi.Mode().IsRegular() {
		return
	}
	tmp, err := os.CreateTemp(dir, ".v-*")
	if err != nil {
		return
	}
	_, werr := tmp.WriteString(strconv.Itoa(v) + "\n")
	if cerr := tmp.Close(); werr != nil || cerr != nil || os.Rename(tmp.Name(), path) != nil {
		_ = os.Remove(tmp.Name())
	}
}

// sendPost posts in as made from version base, or for 0 from the one this
// session knows, and remembers the version it became. It runs after the retry
// id is set, which names what is posted, not what was seen.
func (c *client) sendPost(ctx context.Context, in spec.ShowInput, base int) (spec.ShowOutput, error) {
	in.BaseVersion = base
	if base == 0 && in.ThreadID != "" && in.ThreadID != spec.LatestThread {
		in.BaseVersion = c.knownVersion(in.ThreadID)
	}
	var out spec.ShowOutput
	if err := c.postFiles(ctx, in, &out); err != nil {
		return spec.ShowOutput{}, err
	}
	c.rememberVersion(out.ThreadID, out.Version)
	return mcptools.PostAnswer(out), nil
}
