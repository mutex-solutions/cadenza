package infrastructure

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	sdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/s3"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/hostclient"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

type blobRedirect struct{ sent []string }

func (b *blobRedirect) RoundTrip(r *http.Request) (*http.Response, error) {
	b.sent = append(b.sent, r.Header.Get("traceparent"))
	h := http.Header{}
	status := 200
	if len(b.sent) == 1 {
		h.Set("Location", "https://other.invalid/blob/private")
		status = 302
	}
	return &http.Response{StatusCode: status, Header: h, Body: http.NoBody, Request: r}, nil
}
func TestOnlyOwnBlobGetsTraceparent(t *testing.T) {
	tp := sdk.NewTracerProvider()
	defer func() {
		if err := tp.Shutdown(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	m := &tracework.Monitor{Tracer: tp.Tracer("test")}
	ctx := m.Request(t.Context(), "")
	defer tracework.Finish(ctx, "request")
	old := http.DefaultTransport
	fake := new(blobRedirect)
	http.DefaultTransport = fake
	defer func() { http.DefaultTransport = old }()
	c := NewHostClient(Settings{PublicURL: "https://own.invalid"}).(*hostclient.Client)
	for _, url := range []string{"https://own.invalid/blob/private", "https://own.invalid.other.invalid/blob/private", "https://own.invalid/other"} {
		r, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
		res, err := c.Own.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}
	if len(fake.sent) != 4 || fake.sent[0] == "" {
		t.Fatal("missing traceparent on own blob")
	}
	for _, v := range fake.sent[1:] {
		if v != "" {
			t.Fatal("traceparent escaped own blob origin")
		}
	}
}

type blobBytes struct{}

func (blobBytes) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Request: r, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("abc")), ContentLength: 3}, nil
}

func TestStorageOpenSpanDescribesOnlyOpening(t *testing.T) {
	disk, err := diskblob.New(diskblob.Config{Dir: t.TempDir(), BaseURL: "https://own.invalid", Secret: make([]byte, 32)})
	if err != nil {
		t.Fatal(err)
	}
	sha := fmt.Sprintf("%x", sha256.Sum256([]byte("abc")))
	if err := disk.WriteBlob(t.Context(), sha, 3, strings.NewReader("abc")); err != nil {
		t.Fatal(err)
	}
	bucket, err := s3.New(s3.Config{Endpoint: "https://bucket.invalid", Region: "test", Bucket: "test", AccessKey: "test", SecretKey: "test", HTTPClient: &http.Client{Transport: blobBytes{}}})
	if err != nil {
		t.Fatal(err)
	}
	for name, store := range map[string]files.BlobStore{"disk": disk, "s3": bucket} {
		t.Run(name, func(t *testing.T) {
			rec := tracetest.NewSpanRecorder()
			tp := sdk.NewTracerProvider(sdk.WithSpanProcessor(rec))
			defer func() {
				if err := tp.Shutdown(t.Context()); err != nil {
					t.Error(err)
				}
			}()
			m := &tracework.Monitor{Tracer: tp.Tracer("test")}
			reader, err := store.ReadBlob(m.Background(t.Context()), sha)
			if err != nil {
				t.Fatal(err)
			}
			before := rec.Ended()
			if err := reader.Close(); err != nil {
				t.Fatal(err)
			}
			if len(before) != 1 || len(rec.Ended()) != 1 {
				t.Fatal("expected one span before reading")
			}
			if got := before[0].Name(); got != "storage.open" {
				t.Errorf("%s ended before first read, want storage.open", got)
			}
		})
	}
}
