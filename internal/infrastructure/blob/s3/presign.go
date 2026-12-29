package s3

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// MaxTTL is the longest a SigV4 link can stay valid.
const MaxTTL = 7 * 24 * time.Hour

// VerifiesHash reports whether the store refuses bytes with another hash:
// only in ChecksumSHA256 mode, where the checksum header is signed.
func (s *Store) VerifiesHash() bool { return s.checksum == ChecksumSHA256 }

// validUploadID rejects ids that are empty, too long or would break an HTTP
// header value.
func validUploadID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for i := 0; i < len(id); i++ {
		if id[i] <= ' ' || id[i] > '~' {
			return false
		}
	}
	return true
}

// PresignPut signs a PUT of ref's bytes to media.ObjectKey(ref.SHA256) under
// uploadID. The returned headers are exactly the ones the client must send;
// they are part of the signature, including x-amz-meta-upload-id, which the
// store keeps on the object as the proof of which grant wrote it. In
// ChecksumSHA256 mode they also include x-amz-checksum-sha256, so the store
// refuses bytes with another hash.
func (s *Store) PresignPut(ctx context.Context, uploadID string, ref media.FileRef, ttl time.Duration) (files.Upload, error) {
	return s.presignPut(ctx, media.ObjectKey(ref.SHA256), uploadID, ref, ttl)
}

// PresignStagedPut is PresignPut to uploadID's spare key (stagedKey), for
// stores that can't check hashes: the server reads the bytes
// back and drops the spare key when the upload is confirmed.
func (s *Store) PresignStagedPut(ctx context.Context, uploadID string, ref media.FileRef, ttl time.Duration) (files.Upload, error) {
	if !validUploadID(uploadID) {
		return files.Upload{}, kernel.Invalid("s3: upload id is missing or malformed")
	}
	return s.presignPut(ctx, stagedKey(uploadID), uploadID, ref, ttl)
}

// stagedKey is where an upload without a checksum goes. Uploads that
// are never confirmed stay there; a lifecycle rule on the prefix can expire
// them.
func stagedKey(uploadID string) string { return "staged/" + uploadID }

func (s *Store) presignPut(ctx context.Context, key, uploadID string, ref media.FileRef, ttl time.Duration) (files.Upload, error) {
	ctx, endSpan := tracework.Start(ctx, "storage.presignPut")
	defer endSpan()
	if err := checkTTL(ttl); err != nil {
		return files.Upload{}, err
	}
	if !media.ValidSHA256(ref.SHA256) {
		return files.Upload{}, kernel.Invalid("s3: sha256 %q is not 64 lowercase hex characters", ref.SHA256)
	}
	if !validUploadID(uploadID) {
		return files.Upload{}, kernel.Invalid("s3: upload id is missing or malformed")
	}
	in := &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		ContentType: aws.String(contentType(ref.Type)),
		Metadata:    map[string]string{"upload-id": uploadID},
		// Signed, so an upload can't be larger than the size it was allowed for.
		ContentLength: aws.Int64(ref.Size),
	}
	if s.checksum == ChecksumSHA256 {
		in.ChecksumSHA256 = aws.String(checksumHeader(ref.SHA256))
	}
	req, err := s.presign.PresignPutObject(ctx, in, s3.WithPresignExpires(ttl))
	if err != nil {
		return files.Upload{}, kernel.Internal(err, "s3: signing upload failed")
	}
	exp, err := expiry(req.URL)
	if err != nil {
		return files.Upload{}, kernel.Internal(err, "s3: signed upload link is malformed")
	}
	return files.Upload{
		SHA256:  ref.SHA256,
		URL:     req.URL,
		Method:  req.Method,
		Headers: clientHeaders(req.SignedHeader),
		Expires: exp,
	}, nil
}

// PresignGet signs a GET that the store answers with contentType and a
// Content-Disposition from disposition(contentType, name).
func (s *Store) PresignGet(ctx context.Context, sha256, ct, name string, ttl time.Duration) (files.FileURL, error) {
	ctx, endSpan := tracework.Start(ctx, "storage.presignGet")
	defer endSpan()
	if err := checkTTL(ttl); err != nil {
		return files.FileURL{}, err
	}
	if !media.ValidSHA256(sha256) {
		return files.FileURL{}, kernel.Invalid("s3: sha256 %q is not 64 lowercase hex characters", sha256)
	}
	in := &s3.GetObjectInput{
		Bucket:                     aws.String(s.bucket),
		Key:                        aws.String(media.ObjectKey(sha256)),
		ResponseContentType:        aws.String(servedType(ct)),
		ResponseContentDisposition: aws.String(disposition(ct, name)),
	}
	req, err := s.presign.PresignGetObject(ctx, in, s3.WithPresignExpires(ttl))
	if err != nil {
		return files.FileURL{}, kernel.Internal(err, "s3: signing download failed")
	}
	exp, err := expiry(req.URL)
	if err != nil {
		return files.FileURL{}, kernel.Internal(err, "s3: signed download link is malformed")
	}
	return files.FileURL{URL: req.URL, Expires: exp, ExpiresIn: int(ttl / time.Second)}, nil
}

func checkTTL(ttl time.Duration) error {
	if ttl <= 0 || ttl > MaxTTL {
		return kernel.Invalid("s3: link lifetime %s must be between 1s and %s", ttl, MaxTTL)
	}
	return nil
}

// checksumHeader converts a hex SHA-256 to the value S3 expects in
// x-amz-checksum-sha256: base64 of the raw 32 bytes.
func checksumHeader(hexSHA string) string {
	raw, _ := hex.DecodeString(hexSHA) // validated by the caller
	return base64.StdEncoding.EncodeToString(raw)
}

// clientHeaders is every signed header except those the HTTP client sets
// itself: Host from the URL, and Content-Length, which browsers refuse to take
// from a caller, from the bytes.
func clientHeaders(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for k, v := range h {
		if name := http.CanonicalHeaderKey(k); name == "Host" || name == "Content-Length" || len(v) == 0 {
			continue
		}
		out[http.CanonicalHeaderKey(k)] = v[0]
	}
	return out
}

// expiry reads the exact expiry, in unix ms, from a SigV4 link's
// X-Amz-Date and X-Amz-Expires parameters.
func expiry(link string) (int64, error) {
	u, err := url.Parse(link)
	if err != nil {
		return 0, err
	}
	q := u.Query()
	signed, err := time.Parse("20060102T150405Z", q.Get("X-Amz-Date"))
	if err != nil {
		return 0, err
	}
	secs, err := strconv.Atoi(q.Get("X-Amz-Expires"))
	if err != nil {
		return 0, err
	}
	return kernel.Millis(signed.Add(time.Duration(secs) * time.Second)), nil
}
