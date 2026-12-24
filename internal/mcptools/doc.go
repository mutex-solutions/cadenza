// Package mcptools defines Cadenza's MCP tools once, for both places they are
// served: `cadenza mcp` on an agent's machine (local stdio; file paths are
// read and uploaded by the CLI) and /api/mcp on the server (for cloud agents with
// nothing installed; files are uploaded by signed link first). Names and
// descriptions come from internal/spec.
package mcptools
