// Package account is who has a workspace on this server and how the server
// runs (ADR-0011): the mode (Local or Public), accounts and their roles,
// invites, quotas, reports and the admins' log, and moving an account between
// servers by export and import (R75).
//
// An account's id is the owner id on everything it owns, so every other
// context already keeps accounts apart. Signing in is another context's work
// (ADR-0015); this one gives it the hooks it calls: Create, AcceptInvite,
// ByEmail and CheckSignIn.
package account
