// Package updates serves over-the-air updates of the phone app with Expo's
// open Updates protocol (version 1), and publishes them.
//
// The service is stateless: everything lives in one S3-compatible bucket.
// Only the publisher holds the signing key; the server sends the stored
// bytes and the stored expo-signature verbatim, so a server or bucket that
// is changed without the key can only serve updates the app rejects.
//
// Bucket layout:
//
//	assets/<sha256 hex>                      one file of an update, named by its content; never changed
//	updates/<runtime>/<platform>/<id>.json   one update's manifest and its signature (a Signed)
//	pointers/<runtime>/<platform>.json       what the app gets now (a Pointer): an update id, or a
//	                                         signed rollBackToEmbedded directive; plus a signed
//	                                         noUpdateAvailable directive
//
// <runtime> is the app version (runtimeVersion policy "appVersion") and
// <platform> is "ios" or "android". Publishing uploads the assets, then the
// manifest, then writes the pointer last, so a phone never sees a manifest
// whose files are missing. Rolling back rewrites only the pointer.
package updates
