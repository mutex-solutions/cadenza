// Package webapp serves the built web app (client/apps/web/dist, copied into
// dist/ by `make web`) with a fallback to index.html for app routes such as
// /t/<thread-id>. Without a build it serves a short page saying how to build.
package webapp
