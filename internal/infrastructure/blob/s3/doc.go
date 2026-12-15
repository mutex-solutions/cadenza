// Package s3 is a files.BlobStore over any S3-compatible object store (AWS,
// MinIO, Cloudflare R2, Backblaze B2, Garage). It only signs links: phones and
// agents move the bytes straight to and from the store (plan D9).
package s3
