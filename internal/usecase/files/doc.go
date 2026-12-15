// Package files manages content-addressed files: which uploads are needed,
// signed links, and confirming bytes exist before a post may use them. File
// bytes never pass through the server (plan D9); a BlobStore only signs.
package files
