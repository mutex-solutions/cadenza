package account_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/s3"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

func TestImportAttachmentOverHTTPToS3(t *testing.T) {
	archive := exportWithFiles(t, 1)
	importAttachmentOverHTTP(t, archive, false)
}

func TestImportDamagedAttachmentOverHTTPToS3(t *testing.T) {
	archive := exportWithFiles(t, 1)
	z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	must(t, err)
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "files/") {
			start, err := f.DataOffset()
			must(t, err)
			archive[start] ^= 1
			importAttachmentOverHTTP(t, archive, true)
			return
		}
	}
	t.Fatal("export has no attachment")
}

func importAttachmentOverHTTP(t *testing.T, archive []byte, damaged bool) {
	t.Helper()
	var uploaded atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodHead:
			w.WriteHeader(http.StatusNotFound)
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil || string(body) != "file 0" {
				t.Errorf("PUT body = %q, error = %v", body, err)
			}
			uploaded.Store(true)
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()
	blobs, err := s3.New(s3.Config{Endpoint: srv.URL, Bucket: "cadenza", Region: "us-east-1", AccessKey: "test", SecretKey: "fake"})
	must(t, err)
	dst := testkit.New(t)
	owner, _ := dst.Owner(t)
	svc := account.NewService(account.Deps{Store: dst.Store.Account(), Settings: dst.Store.Settings(), Archive: dst.Store.Archive(),
		Blobs: blobs, Sweeper: files.NewDropper(dst.Store.Files(), blobs), Renderer: testkit.Markdown{}, Clock: dst.Clock})
	must(t, svc.Load(ctx))
	out, err := svc.Import(ctx, owner, "", bytes.NewReader(archive), int64(len(archive)))
	if damaged {
		var invalid *kernel.Error
		if !errors.Is(err, zip.ErrChecksum) || !errors.As(err, &invalid) || invalid.Kind != kernel.KindInvalid ||
			invalid.Fix != "export it again from the server it came from" || uploaded.Load() {
			t.Fatalf("want a damaged-export error with a fix and no upload, got import %+v, error %v, uploaded %t", out, err, uploaded.Load())
		}
		return
	}
	must(t, err)
	if out.Artifacts != 1 || out.Files != 1 || !uploaded.Load() {
		t.Fatalf("import = %+v, attachment uploaded = %t", out, uploaded.Load())
	}
}
