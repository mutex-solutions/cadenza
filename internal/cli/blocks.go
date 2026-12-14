package cli

import (
	"os"
	"path/filepath"
	"strings"
)

// Markers around the block cadenza setup manages in an agent's instruction
// file, so running setup again updates it in place and leaves the rest of
// the file alone.
const (
	markStart = "<!-- cadenza:start -->"
	markEnd   = "<!-- cadenza:end -->"
)

// findBlock returns where the marked block starts and ends in text,
// markers included.
func findBlock(text string) (start, end int, found bool) {
	i := strings.Index(text, markStart)
	if i < 0 {
		return 0, 0, false
	}
	j := strings.Index(text[i:], markEnd)
	if j < 0 {
		return 0, 0, false
	}
	return i, i + j + len(markEnd), true
}

// wrapBlock puts body between the markers.
func wrapBlock(body string) string {
	return markStart + "\n" + body + markEnd
}

// blockBody is what a wrapped block holds between its markers.
func blockBody(block string) string {
	return strings.TrimSuffix(strings.TrimPrefix(block, markStart+"\n"), markEnd)
}

// upsertBlock writes body between the markers in path, replacing an existing
// block or appending a new one. It reports whether the file changed.
func upsertBlock(path, body string) (bool, error) {
	text, err := readIfExists(path)
	if err != nil {
		return false, err
	}
	if start, end, found := findBlock(text); found {
		return writeIfChanged(path, text[:start]+wrapBlock(body)+text[end:])
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if text != "" {
		text += "\n"
	}
	return writeIfChanged(path, text+wrapBlock(body)+"\n")
}

// removeBlock takes the marked block, and the blank line setup put before
// it, out of path. A file left empty was only ever Cadenza's and is removed.
// It reports whether anything changed.
func removeBlock(path string) (bool, error) {
	text, err := readIfExists(path)
	if err != nil {
		return false, err
	}
	start, end, found := findBlock(text)
	if !found {
		return false, nil
	}
	before, after := text[:start], strings.TrimPrefix(text[end:], "\n")
	if after == "" {
		before = strings.TrimRight(before, "\n") + "\n"
	} else {
		before = strings.TrimSuffix(before, "\n")
	}
	rest := before + after
	if strings.TrimSpace(rest) == "" {
		return true, os.Remove(filepath.Clean(path))
	}
	return writeIfChanged(path, rest)
}
