// Command cadenza-gen writes the files generated from internal/spec and the code:
//
//	client/packages/app-transport/src/api.gen.ts  TypeScript types and endpoint table
//	internal/guide/cadenza.md         the agent guide (embedded in the CLI)
//	internal/guide/SKILL.md           the same guide as a Claude Code and Codex skill
//	skills/cadenza/SKILL.md           the same skill, as a Claude Code plugin marketplace
//	docs/cadenza.md                   the same guide, for reading on GitHub
//	docs/reference/*.md               the reference pages of the docs site: the CLI, MCP tools, HTTP API,
//	                                  errors, templates, configuration (internal/app.EnvVars) and the guide
//
// Run it with `make gen`. CI fails if the committed files are stale.
package main
