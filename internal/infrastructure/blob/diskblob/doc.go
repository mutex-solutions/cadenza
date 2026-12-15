// Package diskblob is the trial-mode files.BlobStore: files live in a local
// folder and the Cadenza server itself plays the object store. It hands out
// the same kind of signed links as infrastructure/blob/s3, pointing at Handler, so the
// rest of the system cannot tell the two apart.
package diskblob
