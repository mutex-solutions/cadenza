package files

import (
	"cmp"
	"context"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// DownloadURL signs a link to a file the owner has, which downloads as name:
// what the post, reply or copy being read calls it. The owner's record keeps
// one name for the bytes, the first; it is used when name is empty, so a
// caller who may not see it always gives one.
func (s *Service) DownloadURL(ctx context.Context, owner kernel.OwnerID, sha256, name string) (FileURL, error) {
	if !media.ValidSHA256(sha256) {
		return FileURL{}, kernel.Invalid("bad sha256")
	}
	rec, err := s.repo.GetFile(ctx, owner, sha256)
	if err != nil {
		return FileURL{}, err
	}
	return s.signDownload(ctx, rec, name)
}

// AdoptedURL signs a link to a file Adopt recorded just now, without reading
// its record again.
func (s *Service) AdoptedURL(ctx context.Context, ref media.FileRef) (FileURL, error) {
	return s.signDownload(ctx, &Record{SHA256: ref.SHA256, Type: ref.Type}, ref.Name)
}

// LinkOrigin is the address, as scheme://host[:port], that the links to files
// and the uploads this request gets point to. It signs a link that is given to
// nobody, so it is always the one the store really uses.
func (s *Service) LinkOrigin(ctx context.Context) (string, error) {
	l, err := s.blobs.PresignGet(ctx, strings.Repeat("0", 64), media.TypeOctetStream, "", time.Minute)
	if err != nil {
		return "", kernel.Unavailable("file storage is not reachable")
	}
	u, err := url.Parse(l.URL)
	if err != nil || u.Host == "" {
		return "", kernel.Internal(err, "read where file links point")
	}
	return u.Scheme + "://" + u.Host, nil
}

func (s *Service) signDownload(ctx context.Context, rec *Record, name string) (FileURL, error) {
	u, err := s.blobs.PresignGet(ctx, rec.SHA256, rec.Type, cmp.Or(name, rec.Name), DownloadTTL)
	if err != nil {
		return FileURL{}, kernel.Unavailable("file storage is not reachable")
	}
	return u, nil
}

// Read returns the bytes of a file the owner has, refusing one over limit.
func (s *Service) Read(ctx context.Context, owner kernel.OwnerID, sha256 string, limit int64) ([]byte, error) {
	if !media.ValidSHA256(sha256) {
		return nil, kernel.Invalid("bad sha256")
	}
	rec, err := s.repo.GetFile(ctx, owner, sha256)
	if err != nil {
		return nil, err
	}
	return s.readRecord(ctx, rec, limit)
}

func (s *Service) readRecord(ctx context.Context, rec *Record, limit int64) ([]byte, error) {
	if rec.Size > limit {
		return nil, kernel.Invalid("file %q %s", rec.Name, media.OverLimit(rec.Size, limit, media.KindOf(rec.Type)))
	}
	rc, err := s.blobs.ReadBlob(ctx, rec.SHA256)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	raw, err := io.ReadAll(io.LimitReader(rc, limit))
	if err != nil {
		return nil, kernel.Unavailable("file storage is not reachable")
	}
	return raw, nil
}

// RowURL signs a link to a file from its stored reference, with no read of
// the owner's record: a library page signs one per row.
func (s *Service) RowURL(ctx context.Context, ref media.FileRef) (FileURL, error) {
	if !media.ValidSHA256(ref.SHA256) {
		return FileURL{}, kernel.Invalid("bad sha256")
	}
	u, err := s.blobs.PresignGet(ctx, ref.SHA256, ref.Type, ref.Name, DownloadTTL)
	if err != nil {
		return FileURL{}, kernel.Unavailable("file storage is not reachable")
	}
	return u, nil
}
