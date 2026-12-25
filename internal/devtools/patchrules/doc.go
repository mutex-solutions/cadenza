// Package patchrules says what a patch release may not contain. Before 1.0 a
// release branch (release/vX.Y) takes features and database migrations too.
// One rule stays once its first release is out:
//
//   - No change to the phone app's native side under the old runtime version.
//     Patches reach phones over the air, and an update carries only
//     JavaScript. A patch that changes the native side sets
//     expo.runtimeVersion to its own version: it is a new build, and phones
//     with the older one don't take its updates.
//
// The command is `cadenza-check patch`; RELEASING.md has the whole process.
package patchrules
