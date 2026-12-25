package storetest

// Real file storage for the tests of the report of unused files: a folder as
// the disk store lays it out, and a bucket behind the S3 client. Tests put
// objects in directly, with the time they were written.

import (
	"cmp"
	"context"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/s3"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// leftoverStorage is storage a test fills and the report lists.
type leftoverStorage interface {
	files.Lister
	// put stores an object under key, as the store itself would name it.
	put(t *testing.T, key string, size int64, modified time.Time)
}

// eachStorage runs fn with a way to make an empty storage of each kind.
func eachStorage(t *testing.T, fn func(t *testing.T, empty func() leftoverStorage)) {
	t.Run("disk", func(t *testing.T) { fn(t, func() leftoverStorage { return diskFolder(t.TempDir()) }) })
	t.Run("s3", func(t *testing.T) { fn(t, func() leftoverStorage { return newListBucket(t) }) })
}

type diskFolder string

func (d diskFolder) ListStored(c context.Context, fn func(files.StoredObject) error) error {
	return diskblob.Folder(d).ListStored(c, fn)
}

// put writes sha256/<hash> as sha256/ab/<rest>; other keys as they are.
func (d diskFolder) put(t *testing.T, key string, size int64, modified time.Time) {
	t.Helper()
	path := filepath.Join(string(d), filepath.FromSlash(key))
	if sha, ok := strings.CutPrefix(key, "sha256/"); ok && len(sha) > 2 {
		path = filepath.Join(string(d), "sha256", sha[:2], sha[2:])
	}
	must(t, os.MkdirAll(filepath.Dir(path), 0o750))
	must(t, os.WriteFile(path, make([]byte, size), 0o600))
	must(t, os.Chtimes(path, modified, modified))
}

// listBucket is an S3 bucket that only lists, two keys a page.
type listBucket struct {
	*s3.Store
	mu      sync.Mutex
	objects map[string]files.StoredObject
	status  int // when set, the answer to every request
	lists   int
}

func newListBucket(t *testing.T) *listBucket {
	t.Helper()
	b := &listBucket{objects: map[string]files.StoredObject{}}
	srv := httptest.NewServer(b)
	t.Cleanup(srv.Close)
	st, err := s3.New(s3.Config{Endpoint: srv.URL, Region: "us-east-1", Bucket: "cadenza", AccessKey: "k", SecretKey: "s", MaxAttempts: 1})
	must(t, err)
	b.Store = st
	return b
}

func (b *listBucket) put(_ *testing.T, key string, size int64, modified time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.objects[key] = files.StoredObject{Size: size, Modified: modified}
}

func (b *listBucket) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	q := r.URL.Query()
	if b.status != 0 || r.Method != http.MethodGet || q.Get("list-type") != "2" {
		w.WriteHeader(cmp.Or(b.status, http.StatusMethodNotAllowed))
		return
	}
	b.lists++
	type content struct {
		Key          string
		LastModified string
		Size         int64
	}
	var out struct {
		XMLName               xml.Name `xml:"ListBucketResult"`
		IsTruncated           bool
		NextContinuationToken string `xml:",omitempty"`
		Contents              []content
	}
	var keys []string
	for k := range b.objects {
		if strings.HasPrefix(k, q.Get("prefix")) && k > q.Get("continuation-token") {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	if len(keys) > 2 {
		keys, out.IsTruncated, out.NextContinuationToken = keys[:2], true, keys[1]
	}
	for _, k := range keys {
		o := b.objects[k]
		out.Contents = append(out.Contents, content{k, o.Modified.UTC().Format("2006-01-02T15:04:05.000Z"), o.Size})
	}
	w.Header().Set("Content-Type", "application/xml")
	_ = xml.NewEncoder(w).Encode(out)
}
