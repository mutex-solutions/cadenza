package notices

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// licenceFile matches the files whose text a licence asks to pass on. A
// source file such as license.go is not one.
var licenceFile = regexp.MustCompile(`(?i)^(licen[cs]es?|copying|notices?|patents|copyright|unlicense|ofl)([-_.][a-z0-9-_]+)?(\.(txt|md|markdown))?$`)

var sourceFile = regexp.MustCompile(`(?i)\.(go|js|mjs|cjs|ts|json|html)$`)

// Texts reads the licence files of dir and of the folders above it up to
// root: a package copied into a module keeps its own licence beside it.
func Texts(root, dir string) ([]Text, error) {
	var out []Text
	for {
		here, err := textsIn(root, dir)
		if err != nil {
			return nil, err
		}
		out = append(out, here...)
		if dir == root || !strings.HasPrefix(dir, root+string(filepath.Separator)) {
			return out, nil
		}
		dir = filepath.Dir(dir)
	}
}

// textsIn reads the licence files of one folder, named from root.
func textsIn(root, dir string) ([]Text, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []Text
	for _, e := range entries {
		if !e.Type().IsRegular() || !licenceFile.MatchString(e.Name()) || sourceFile.MatchString(e.Name()) {
			continue
		}
		body, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		out = append(out, Text{File: filepath.ToSlash(rel), Body: string(body)})
	}
	return out, nil
}
