// Package webauthn implements access.Passkeys with go-webauthn: it builds the
// options a browser needs to create or use a passkey, and verifies what the
// browser sends back (challenge, origin, relying party, signature, counter).
//
// Passkeys are discoverable (resident) credentials with no attestation: the
// server trusts the key it registered, not the make of the authenticator.
// Ceremony state is go-webauthn's SessionData as JSON; access stores it
// server-side between the two halves of a ceremony.
package webauthn
