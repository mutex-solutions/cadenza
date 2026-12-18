// Package webapp serves the built web app (client/apps/web/dist, copied into
// dist/ by `make web`) with a fallback to index.html for app routes such as
// /t/<thread-id>. Without a build it serves a short page saying how to build.
// Site serves the same build on its own origin, apart from the API
// (cmd/cadenza-web), and WritePages writes it as static files for Cloudflare
// Pages with the same behaviour; the security headers are shared by all.
package webapp
