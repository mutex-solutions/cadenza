// Command cadenza-gen writes the files generated from internal/spec and the code:
//
//	client/packages/app-transport/src/api.gen.ts  TypeScript types, and the calls of the web app's first screen
//	client/packages/app-transport/src/api.later.gen.ts  every other call
//	client/packages/app-state/src/keys/quoteSigns.gen.ts  what looks like the end of a quote, from internal/kernel
//	internal/guide/cadenza.md         the agent guide (embedded in the CLI)
//	internal/guide/SKILL.md           the same guide as a Claude Code and Codex skill
//	skills/cadenza/SKILL.md           the same skill, as a Claude Code plugin marketplace
//	docs/cadenza.md                   the same guide, for reading on GitHub
//	docs/reference/*.md               the reference pages the docs site publishes: the CLI, MCP tools,
//	                                  HTTP API, errors, templates, configuration (internal/app.EnvVars), the guide
//	docs/reference/reference.json     every command, flag, tool, endpoint, variable, error kind and exit code,
//	                                  for checking the site's hand-written pages against the code
//
// Run it with `make gen`. CI fails if the committed files are stale.
package main
