// Package patchrules says what a patch release may not contain. A release
// branch (release/vX.Y) takes only fixes once its first release is out:
//
//   - No change to the phone app's native side. Its patches reach phones over
//     the air, and an update carries only JavaScript.
//   - No database migration. Migrations are numbered in one row; one added on
//     a release branch would take a number main gives to another.
//
// The command is `cadenza-check patch`; RELEASING.md has the whole process.
package patchrules
