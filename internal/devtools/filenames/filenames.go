package filenames

import (
	"path"
	"slices"
	"strings"
)

// phoneApp is where imports leave the ending out.
const phoneApp = "client/apps/mobile/"

var codeEndings = []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"}

// Clashes returns the files, in the order given, that an earlier one can be
// taken for, each with that earlier file. Paths have forward slashes.
func Clashes(files []string) [][2]string {
	var out [][2]string
	paths := make(map[string]string, len(files))
	imports := map[string]string{}
	for _, f := range files {
		key := strings.ToLower(f)
		if earlier, ok := paths[key]; ok && earlier != f {
			out = append(out, [2]string{earlier, f})
			continue
		}
		paths[key] = f

		if !strings.HasPrefix(f, phoneApp) || !slices.Contains(codeEndings, path.Ext(f)) {
			continue
		}
		name := withoutExtension(f)
		key = strings.ToLower(name)
		if earlier, ok := imports[key]; !ok {
			imports[key] = f
		} else if withoutExtension(earlier) != name {
			out = append(out, [2]string{earlier, f})
		}
	}
	return out
}

func withoutExtension(file string) string {
	return strings.TrimSuffix(file, path.Ext(file))
}
