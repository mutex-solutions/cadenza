package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	root := flag.String("root", ".", "repository root")
	flag.Parse()
	for path, body := range generated() {
		full := filepath.Join(*root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil { //nolint:gosec // source tree directories, readable by all
			fail(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil { //nolint:gosec // generated source files, committed to git
			fail(err)
		}
	}
}

func generated() map[string]string {
	files := map[string]string{
		"client/packages/app-transport/src/api.gen.ts":         TypeScript(),
		"client/packages/app-transport/src/api.later.gen.ts":   LaterTypeScript(),
		"client/packages/app-transport/src/api.keys.gen.ts":    KeyTypeScript(),
		"client/packages/app-state/src/keys/quoteSigns.gen.ts": quoteSigns(),
		"internal/guide/cadenza.md":                            Guide(),
		"internal/guide/SKILL.md":                              Skill(),
		"skills/cadenza/SKILL.md":                              Skill(),
		"docs/cadenza.md":                                      Guide(),
		"docs/reference/reference.json":                        ReferenceJSON(),
	}
	for path, body := range referencePages() {
		files[path] = body
	}
	return files
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "cadenza-gen:", err)
	os.Exit(1)
}
