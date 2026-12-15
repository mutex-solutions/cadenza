// Package spec is Cadenza's contract (plan D4): every command and every API
// call is defined here once, as Go types plus a short description. The HTTP
// routes, the CLI, the MCP tools, the TypeScript types and cadenza.md are all
// built from this package, and tests check that none of them drift.
//
// Wire types only: no behaviour, no imports beyond media and the standard library.
package spec
