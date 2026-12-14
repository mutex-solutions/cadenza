package cli

import "strings"

// Markers around the block older versions of cadenza setup put in an
// agent's instruction file (CLAUDE.md, AGENTS.md, GEMINI.md). Every
// supported agent now loads the guide as a skill, so setup only takes these
// blocks out, leaving the rest of the file as it was.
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

// hasBlock reports whether the file at path holds a marked block.
func hasBlock(path string) (bool, error) {
	text, err := readIfExists(path)
	if err != nil {
		return false, err
	}
	_, _, found := findBlock(text)
	return found, nil
}

// removeBlock takes the marked block, and the blank line setup put before
// it, out of path. A file left empty was only ever Cadenza's and is removed
// (through a symlink, only emptied). It reports whether anything changed.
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
		return true, emptyOut(path)
	}
	return writeIfChanged(path, rest)
}
