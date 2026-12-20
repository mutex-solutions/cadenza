// Package account is who has a workspace on this server and how the server
// runs: the mode (Local or Public), accounts and roles, invites, quotas,
// reports, the admins' log, and export and import between servers.
//
// An account's id is the owner id on everything it owns, so other contexts
// already keep accounts apart. Sign-in lives elsewhere and calls Create,
// AcceptInvite, ByEmail and CheckSignIn.
package account
