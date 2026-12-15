// Package oidc signs people in with a company's OpenID Connect provider
// (Keycloak, Authentik, Okta, Entra ID, Google Workspace). It implements
// access.SSO: the authorization code flow with PKCE (S256), state and nonce,
// and full checks of the ID token (signature from the provider's published
// keys, issuer, audience and expiry) before access sees any claim (R49,
// ADR-0015).
//
// Each issuer's discovery document is fetched once and kept for a while; its
// key set re-reads the provider's keys when a token names a key it does not
// know, so a provider that rotates its keys keeps working.
package oidc
