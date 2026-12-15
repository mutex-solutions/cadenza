// Package safedial makes HTTP clients that connect only to public internet
// addresses, for requests to addresses someone else chose: push endpoints
// from device registrations, share hosts from a person's settings. Without
// it anyone signed in could make the server post to its own network (SSRF).
package safedial
