package s3

import (
	"context"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

var _ files.Lister = (*Store)(nil)

// ListStored calls fn for every stored file and every spare copy of an
// upload in the bucket, page by page. Keys the server doesn't make are passed over.
func (s *Store) ListStored(ctx context.Context, fn func(files.StoredObject) error) error {
	filePrefix, stagedPrefix := media.ObjectKey(""), stagedKey("")
	for _, prefix := range []string{filePrefix, stagedPrefix} {
		pages := s3.NewListObjectsV2Paginator(s.api, &s3.ListObjectsV2Input{Bucket: aws.String(s.bucket), Prefix: aws.String(prefix)})
		next := ""
		for pages.HasMorePages() {
			page, err := pages.NextPage(ctx)
			if err != nil {
				e := kernel.Unavailable("s3: listing objects failed")
				e.Err = err
				return e
			}
			before := next
			if next = aws.ToString(page.NextContinuationToken); aws.ToBool(page.IsTruncated) && (next == "" || next == before) {
				return kernel.Unavailable("s3: the bucket's list stops halfway: there are more objects, but not how to get them")
			}
			for _, o := range page.Contents {
				obj := files.StoredObject{Size: aws.ToInt64(o.Size), Modified: aws.ToTime(o.LastModified)}
				name := strings.TrimPrefix(aws.ToString(o.Key), prefix)
				switch {
				case prefix == filePrefix && media.ValidSHA256(name):
					obj.SHA256 = name
				case prefix == stagedPrefix && kernel.HasPrefix(name, files.UploadIDPrefix):
					obj.UploadID = name
				default:
					continue
				}
				if err := fn(obj); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
