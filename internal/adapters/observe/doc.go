// Package observe is how the server reports on itself: a request id on
// every request, one structured log line per request, and the request
// metrics that /metrics exposes in the Prometheus text format. It never
// records a request's content, query string, headers or credentials: only
// the method, the route pattern (no ids from the path), the status, the
// duration and the size of the response.
package observe
