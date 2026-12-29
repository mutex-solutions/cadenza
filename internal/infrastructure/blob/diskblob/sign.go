package diskblob

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/linkbase"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// link is what a signed URL grants: one method on one file until exp
// (unix seconds), served or accepted as typ. Size and upload are set only
// for PUT; upload is the grant whose id the PUT records as the blob's proof.
type link struct {
	method string
	sha    string
	exp    int64
	typ    string
	name   string
	size   int64
	upload string
}

// VerifiesHash is true: Handler refuses bytes whose SHA-256 differs.
func (s *Store) VerifiesHash() bool { return true }

// validUploadID rejects ids that are empty, too long or would break an HTTP
// header or query value.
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

// PresignPut signs a PUT of ref's bytes to Handler under uploadID. The client
// must send the returned Content-Type; Handler rejects bytes whose size or
// SHA-256 differ from ref and records uploadID as the blob's proof.
func (s *Store) PresignPut(ctx context.Context, uploadID string, ref media.FileRef, ttl time.Duration) (files.Upload, error) {
	ctx, endSpan := tracework.Start(ctx, "storage.presignPut")
	defer endSpan()
	if !media.ValidSHA256(ref.SHA256) {
		return files.Upload{}, kernel.Invalid("diskblob: sha256 %q is not 64 lowercase hex characters", ref.SHA256)
	}
	if !validUploadID(uploadID) {
		return files.Upload{}, kernel.Invalid("diskblob: upload id is missing or malformed")
	}
	if ref.Size <= 0 || ref.Size > s.maxBytes {
		return files.Upload{}, kernel.Invalid("diskblob: size %d must be between 1 and %d bytes", ref.Size, s.maxBytes)
	}
	if ttl <= 0 {
		return files.Upload{}, kernel.Invalid("diskblob: link lifetime must be positive")
	}
	l := link{method: http.MethodPut, sha: ref.SHA256, exp: s.expiry(ttl), typ: contentType(ref.Type), size: ref.Size, upload: uploadID}
	return files.Upload{
		SHA256:  ref.SHA256,
		URL:     s.url(ctx, l),
		Method:  http.MethodPut,
		Headers: map[string]string{"Content-Type": l.typ},
		Expires: l.exp * 1000,
	}, nil
}

// PresignGet signs a GET that Handler serves with contentType and a
// Content-Disposition made from name.
func (s *Store) PresignGet(ctx context.Context, sha256, ct, name string, ttl time.Duration) (files.FileURL, error) {
	ctx, endSpan := tracework.Start(ctx, "storage.presignGet")
	defer endSpan()
	if !media.ValidSHA256(sha256) {
		return files.FileURL{}, kernel.Invalid("diskblob: sha256 %q is not 64 lowercase hex characters", sha256)
	}
	if ttl <= 0 {
		return files.FileURL{}, kernel.Invalid("diskblob: link lifetime must be positive")
	}
	if media.ValidName(name) != nil {
		name = ""
	}
	l := link{method: http.MethodGet, sha: sha256, exp: s.expiry(ttl), typ: contentType(ct), name: name}
	return files.FileURL{URL: s.url(ctx, l), Expires: l.exp * 1000, ExpiresIn: int(ttl / time.Second)}, nil
}

// expiry rounds up to whole seconds so a link never expires early.
func (s *Store) expiry(ttl time.Duration) int64 {
	t := s.clock.Now().Add(ttl)
	exp := t.Unix()
	if t.Nanosecond() > 0 {
		exp++
	}
	return exp
}

func (s *Store) url(ctx context.Context, l link) string {
	q := url.Values{}
	q.Set("exp", strconv.FormatInt(l.exp, 10))
	q.Set("type", l.typ)
	if l.name != "" {
		q.Set("name", l.name)
	}
	if l.method == http.MethodPut {
		q.Set("size", strconv.FormatInt(l.size, 10))
		q.Set("upload", l.upload)
	}
	q.Set("sig", s.sign(l))
	return s.base(ctx) + PathPrefix + l.sha + "?" + q.Encode()
}

// base is where links point: the address the client reached the server at
// when the request set one (linkbase), else BaseURL. The
// signature does not cover it, so the same link works at any address the
// server answers on.
func (s *Store) base(ctx context.Context) string {
	if b := linkbase.Files(ctx); b != "" {
		return b
	}
	return s.baseURL
}

// sign is hex HMAC-SHA256 over every field of l. Each field is length
// prefixed, so no value can spill into the next.
func (s *Store) sign(l link) string {
	m := hmac.New(sha256.New, s.secret)
	for _, f := range []string{l.method, l.sha, strconv.FormatInt(l.exp, 10), l.typ, l.name, strconv.FormatInt(l.size, 10), l.upload} {
		fmt.Fprintf(m, "%d:%s;", len(f), f)
	}
	return hex.EncodeToString(m.Sum(nil))
}

// parse reads and checks the link for request r on file sha. It fails when
// the signature does not match or the link has expired.
func (s *Store) parse(r *http.Request, sha string) (link, error) {
	q := r.URL.Query()
	l := link{method: r.Method, sha: sha, typ: q.Get("type"), name: q.Get("name")}
	if r.Method == http.MethodHead {
		l.method = http.MethodGet // a GET link also allows HEAD
	}
	var err error
	if l.exp, err = strconv.ParseInt(q.Get("exp"), 10, 64); err != nil {
		return link{}, kernel.Forbidden("link has no valid expiry")
	}
	if l.method == http.MethodPut {
		if l.size, err = strconv.ParseInt(q.Get("size"), 10, 64); err != nil || l.size <= 0 {
			return link{}, kernel.Forbidden("link has no valid size")
		}
		if l.upload = q.Get("upload"); !validUploadID(l.upload) {
			return link{}, kernel.Forbidden("link has no valid upload id")
		}
	}
	got, err := hex.DecodeString(q.Get("sig"))
	if err != nil {
		return link{}, kernel.Forbidden("link signature is malformed")
	}
	want, _ := hex.DecodeString(s.sign(l))
	if !hmac.Equal(got, want) {
		return link{}, kernel.Forbidden("link signature does not match")
	}
	if s.clock.Now().Unix() > l.exp {
		return link{}, kernel.Forbidden("link has expired")
	}
	return l, nil
}
