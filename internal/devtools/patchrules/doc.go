// Package patchrules says what a patch release may not contain. Before 1.0 a
// release branch (release/vX.Y) takes features and database migrations too.
// One rule stays once its first release is out, in both directions:
//
//   - A change to the phone app's native side is a build of its own, and
//     nothing else is. Patches reach phones over the air, and an update
//     carries only JavaScript. A patch that changes the native side sets
//     expo.runtimeVersion to its own version, and phones with the older build
//     don't take its updates. A patch that doesn't change it keeps the
//     runtime version, or those phones would wait for the stores.
//
// The native side is what the official app is built from, not which files
// changed: client/apps/mobile/scripts/native-side.mjs lists it.
//
// The command is `cadenza-check patch`; RELEASING.md has the whole process.
package patchrules
