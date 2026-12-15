// Package fcm sends notifications through Firebase Cloud Messaging HTTP v1
// (provider "fcm") with the self-hoster's own service account. It uses only
// the standard library: it signs the OAuth2 JWT itself, exchanges it for an
// access token and caches that token until it expires.
package fcm
