// Command cadenza-gen writes the files generated from internal/spec:
//
//	web/packages/app-transport/src/api.gen.ts  TypeScript types and endpoint table
//	internal/guide/cadenza.md         the agent guide (embedded in the CLI)
//	internal/guide/SKILL.md           the same guide as a Claude Code and Codex skill
//	docs/cadenza.md                   the same guide, for reading on GitHub
//
// Run it with `make gen`. CI fails if the committed files are stale.
package main
