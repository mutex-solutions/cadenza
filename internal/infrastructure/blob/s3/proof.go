package s3

import "context"

// UploadProof returns the object's size and the upload id its
// x-amz-meta-upload-id metadata carries, or "" when the server wrote the
// bytes itself. exists is false when no object is stored.
func (s *Store) UploadProof(ctx context.Context, sha256 string) (int64, string, bool, error) {
	return s.head(ctx, sha256)
}
