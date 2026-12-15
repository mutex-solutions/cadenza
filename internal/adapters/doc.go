// Package adapters wires the inbound adapters (the HTTP API and the MCP
// endpoint) over the use cases. Its sub-packages are the only server code
// that speaks HTTP; they hold no business rules and no SQL.
package adapters
