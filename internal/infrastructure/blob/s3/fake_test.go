package s3

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	testAccess = "AKIDTEST"
	testSecret = "secret/test+key"
	testRegion = "us-east-1"
	testBucket = "cadenza"
)

// fakeS3 is a tiny S3: it checks SigV4 presigned PUTs and GETs like a real
// store would (signature, signed headers, x-amz-checksum-sha256) and answers
// HEAD from what was stored.
type fakeS3 struct {
	t       *testing.T
	mu      sync.Mutex
	objects map[string][]byte // path -> bytes
	uploads map[string]string // path -> x-amz-meta-upload-id
	heads   map[string]int    // path -> forced HEAD status
	// buckets holds the buckets made by CreateBucket ("/name" -> location
	// constraint body); nil until the first one.
	buckets map[string]string
	// createStatus, when set, is the answer to every CreateBucket.
	createStatus int
	// cors holds the last PutBucketCors body per bucket path.
	cors map[string]string
	// corsStatus, when set, is the answer to every PutBucketCors.
	corsStatus int
}

func newFakeS3(t *testing.T) *fakeS3 {
	return &fakeS3{t: t, objects: map[string][]byte{}, uploads: map[string]string{}, heads: map[string]int{}}
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if isBucketPath(r.URL.Path) && f.serveBucket(w, r) {
		return
	}
	f.serveObject(w, r)
}

// The server signs its own writes in the header. Client uploads use the query.
func verifyPut(r *http.Request) string {
	if strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") && r.Header.Get("X-Amz-Meta-Upload-Id") == "" && r.URL.Query().Get("X-Amz-Signature") == "" {
		return ""
	}
	return verifyPresigned(r)
}

func (f *fakeS3) serveObject(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodHead:
		if code, ok := f.heads[r.URL.Path]; ok {
			w.WriteHeader(code)
			return
		}
		b, ok := f.objects[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		if id := f.uploads[r.URL.Path]; id != "" {
			w.Header().Set("X-Amz-Meta-Upload-Id", id)
		}
		w.WriteHeader(http.StatusOK)
	case http.MethodPut:
		if msg := verifyPut(r); msg != "" {
			http.Error(w, msg, http.StatusForbidden)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if want := r.Header.Get("X-Amz-Checksum-Sha256"); want != "" {
			sum := sha256.Sum256(body)
			if base64.StdEncoding.EncodeToString(sum[:]) != want {
				http.Error(w, "BadDigest", http.StatusBadRequest)
				return
			}
		}
		f.objects[r.URL.Path] = body
		f.uploads[r.URL.Path] = r.Header.Get("X-Amz-Meta-Upload-Id")
		w.WriteHeader(http.StatusOK)
	case http.MethodDelete:
		delete(f.objects, r.URL.Path)
		delete(f.uploads, r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	case http.MethodGet:
		// The server's own reads are signed in the Authorization header,
		// links in the query.
		if r.Header.Get("Authorization") != "" {
			b, ok := f.objects[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(b)
			return
		}
		if msg := verifyPresigned(r); msg != "" {
			http.Error(w, msg, http.StatusForbidden)
			return
		}
		b, ok := f.objects[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		q := r.URL.Query()
		w.Header().Set("Content-Type", q.Get("response-content-type"))
		w.Header().Set("Content-Disposition", q.Get("response-content-disposition"))
		_, _ = w.Write(b)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func isBucketPath(p string) bool {
	return strings.Count(p, "/") == 1
}

// serveBucket answers HeadBucket for buckets it made, CreateBucket and
// PutBucketCors. It
// returns false to leave other bucket requests to ServeHTTP.
func (f *fakeS3) serveBucket(w http.ResponseWriter, r *http.Request) bool {
	switch {
	case r.Method == http.MethodPut && r.URL.Query().Has("cors"):
		if f.corsStatus != 0 {
			w.WriteHeader(f.corsStatus)
			return true
		}
		body, _ := io.ReadAll(r.Body)
		if f.cors == nil {
			f.cors = map[string]string{}
		}
		f.cors[r.URL.Path] = string(body)
		w.WriteHeader(http.StatusOK)
		return true
	case r.Method == http.MethodHead && f.heads[r.URL.Path] == 0:
		if _, ok := f.buckets[r.URL.Path]; ok {
			w.WriteHeader(http.StatusOK)
		} else {
			w.WriteHeader(http.StatusNotFound)
		}
		return true
	case r.Method == http.MethodPut && r.Header.Get("Authorization") != "":
		if f.createStatus != 0 {
			w.WriteHeader(f.createStatus)
			if f.createStatus == http.StatusConflict {
				_, _ = io.WriteString(w, `<Error><Code>BucketAlreadyOwnedByYou</Code></Error>`)
			}
			return true
		}
		body, _ := io.ReadAll(r.Body)
		if f.buckets == nil {
			f.buckets = map[string]string{}
		}
		f.buckets[r.URL.Path] = string(body)
		w.WriteHeader(http.StatusOK)
		return true
	}
	return false
}

// verifyPresigned recomputes the SigV4 query signature from the request as
// received. It returns "" when the signature matches.
func verifyPresigned(r *http.Request) string {
	q := r.URL.Query()
	if q.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" {
		return "missing algorithm"
	}
	if q.Has("x-amz-sdk-checksum-algorithm") || q.Has("X-Amz-Sdk-Checksum-Algorithm") {
		return "unexpected x-amz-sdk-checksum-algorithm"
	}
	signed := strings.Split(q.Get("X-Amz-SignedHeaders"), ";")
	var hdrs strings.Builder
	for _, h := range signed {
		v := r.Header.Get(h)
		if h == "host" {
			v = r.Host
		}
		if v == "" {
			return "signed header " + h + " not sent"
		}
		hdrs.WriteString(h + ":" + strings.TrimSpace(v) + "\n")
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		if k != "X-Amz-Signature" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var qs []string
	for _, k := range keys {
		qs = append(qs, awsEscape(k)+"="+awsEscape(q.Get(k)))
	}
	canonical := strings.Join([]string{
		r.Method, r.URL.EscapedPath(), strings.Join(qs, "&"),
		hdrs.String(), q.Get("X-Amz-SignedHeaders"), "UNSIGNED-PAYLOAD",
	}, "\n")
	date := q.Get("X-Amz-Date")
	scope := date[:8] + "/" + testRegion + "/s3/aws4_request"
	sum := sha256.Sum256([]byte(canonical))
	toSign := "AWS4-HMAC-SHA256\n" + date + "\n" + scope + "\n" + hex.EncodeToString(sum[:])
	key := []byte("AWS4" + testSecret)
	for _, part := range []string{date[:8], testRegion, "s3", "aws4_request"} {
		key = hmacSHA(key, part)
	}
	if hex.EncodeToString(hmacSHA(key, toSign)) != q.Get("X-Amz-Signature") {
		return "SignatureDoesNotMatch"
	}
	return ""
}

func hmacSHA(key []byte, s string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(s))
	return m.Sum(nil)
}

func awsEscape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}
