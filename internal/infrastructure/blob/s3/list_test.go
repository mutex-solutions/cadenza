package s3

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// listKeys is what ListStored makes of one page with these keys, which says
// so in more: that it is the last one, or how to go on.
func listKeys(t *testing.T, more string, keys ...string) ([]string, error) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprintf(w, `<ListBucketResult>%s`, more)
		for _, k := range keys {
			if strings.HasPrefix(k, r.URL.Query().Get("prefix")) {
				fmt.Fprintf(w, `<Contents><Key>%s</Key><Size>1</Size><LastModified>2026-01-02T03:04:05.000Z</LastModified></Contents>`, k)
			}
		}
		fmt.Fprint(w, `</ListBucketResult>`)
	}))
	defer srv.Close()
	st, err := New(Config{Endpoint: srv.URL, Region: testRegion, Bucket: testBucket, AccessKey: testAccess, SecretKey: testSecret, MaxAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	err = st.ListStored(context.Background(), func(o files.StoredObject) error {
		if got = append(got, o.SHA256+o.UploadID); len(got) > 100 {
			return errors.New("the list never ends")
		}
		return nil
	})
	return got, err
}

// Only what the server itself stores is named: a bucket can hold other things.
func TestListStoredNamesOnlyTheServersObjects(t *testing.T) {
	sha, now, before := strings.Repeat("a", 64), kernel.NewID("u"), "u_abcdefghijklmnop"
	got, err := listKeys(t, "<IsTruncated>false</IsTruncated>", "sha256/"+sha, "sha256/notes.txt", "sha256/x/"+sha, "staged/"+now, "staged/"+before,
		"staged/other/project.txt", "staged/readme", "staged/", "staged/t_abcdefghijklmnopqrstuvwxyz")
	if want := []string{sha, now, before}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("listed %q, %v, want %q", got, err, want)
	}
}

// A page that says there are more, but not how to get them, is half a list; so
// is one that leads to itself.
func TestListStoredFailsOnHalfAList(t *testing.T) {
	for name, more := range map[string]string{
		"no way on":      "<IsTruncated>true</IsTruncated>",
		"the same again": "<IsTruncated>true</IsTruncated><NextContinuationToken>a</NextContinuationToken>",
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := listKeys(t, more, "sha256/"+strings.Repeat("a", 64)); !kernel.Is(err, kernel.KindUnavailable) {
				t.Fatalf("half a list gave %d files and %v, want an error", len(got), err)
			}
		})
	}
}
