package prepare

import (
	"bytes"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// CheckSecrets refuses a file whose name says it holds secrets (.env,
// .env.*, *.pem, *.key, id_rsa, credentials.json, .npmrc, .netrc and the
// like), also when path is a link to one, or whose first bytes are a private
// key.
func CheckSecrets(path string, head []byte) error {
	refused := slices.ContainsFunc(namesOf(runtime.GOOS, path), media.SecretFileName)
	if !refused && bytes.Contains(head, []byte("-----BEGIN")) && bytes.Contains(head, []byte("PRIVATE KEY-----")) {
		refused = true
	}
	if refused {
		return kernel.Invalid("%s looks like a secrets file; cadenza does not upload it", filepath.Base(path)).
			WithFix("do not show secrets; show a redacted copy or describe the setting instead")
	}
	return nil
}

// namesOf are the names of the file at path on a system goos: the one given
// and, through links, that of the file itself. On Windows "name:stream" opens
// a part of the file "name", which is then the file.
func namesOf(goos, path string) []string {
	names := []string{path}
	if goos == "windows" {
		base := strings.LastIndexAny(path, `/\`) + 1
		if file, _, ok := strings.Cut(path[base:], ":"); ok {
			path = path[:base] + file
			names = append(names, path)
		}
	}
	// A path that can't be followed is judged by the names it shows.
	if target, err := filepath.EvalSymlinks(path); err == nil {
		names = append(names, target)
	}
	return names
}
