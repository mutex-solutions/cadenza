// Package mcphttp serves Cadenza's MCP tools over Streamable HTTP at /mcp,
// for cloud agents with nothing installed (plan D3). Callers authenticate
// with a session key as a Bearer token; files are uploaded by signed link
// (the upload tool) before they are shown.
package mcphttp
