// Command cadenza-gen writes the files generated from internal/spec:
//
//	web/packages/app-transport/src/api.gen.ts  TypeScript types and endpoint table
//	internal/guide/cadenza.md         the agent guide (embedded in the CLI)
//	internal/guide/SKILL.md           the same guide as a Claude Code and Codex skill
//	docs/cadenza.md                   the same guide, for reading on GitHub
//
// Run it with `make gen`. CI fails if the committed files are stale.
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

// generated maps each generated file to its content.
func generated() map[string]string {
	return map[string]string{
		"web/packages/app-transport/src/api.gen.ts": TypeScript(),
		"internal/guide/cadenza.md":                 Guide(),
		"internal/guide/SKILL.md":                   Skill(),
		"docs/cadenza.md":                           Guide(),
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "cadenza-gen:", err)
	os.Exit(1)
}
