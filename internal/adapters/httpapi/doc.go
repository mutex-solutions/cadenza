// Package httpapi serves Cadenza's HTTP API. Every route comes from
// spec.Endpoints; a test fails if an endpoint has no handler or a handler has
// no endpoint, so the API and its contract cannot drift (plan D4).
package httpapi
