// Package softauthn is a software passkey authenticator for tests: it answers
// the options a server sends to navigator.credentials.create and .get the way
// a browser and a platform authenticator would, with ES256 keys held in
// memory. Options let a test tamper with an answer (another challenge, an
// old counter) to check that the server refuses it.
package softauthn
