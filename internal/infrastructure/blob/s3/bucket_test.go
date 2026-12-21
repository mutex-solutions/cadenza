package s3

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestEnsureBucketCreatesAMissingBucket(t *testing.T) {
	fake := newFakeS3(t)
	srv := httptest.NewServer(fake)
	defer srv.Close()
	s := newStore(t, testConfig(srv.URL))

	created, err := s.EnsureBucket(context.Background())
	if err != nil || !created {
		t.Fatalf("EnsureBucket = %v, %v; want created", created, err)
	}
	if body, ok := fake.buckets["/"+testBucket]; !ok || body != "" {
		t.Fatalf("buckets = %v; want %q with no location in us-east-1", fake.buckets, testBucket)
	}
	if err := s.Check(context.Background()); err != nil {
		t.Fatalf("Check after create: %v", err)
	}
	created, err = s.EnsureBucket(context.Background())
	if err != nil || created {
		t.Fatalf("second EnsureBucket = %v, %v; want existing", created, err)
	}
}

func TestEnsureBucketNamesOtherRegions(t *testing.T) {
	fake := newFakeS3(t)
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := testConfig(srv.URL)
	cfg.Region = "eu-west-1"
	s := newStore(t, cfg)
	if _, err := s.EnsureBucket(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fake.buckets["/"+testBucket], "<LocationConstraint>eu-west-1</LocationConstraint>") {
		t.Fatalf("create body = %q", fake.buckets["/"+testBucket])
	}
}

func TestEnsureBucketAcceptsARaceItLost(t *testing.T) {
	fake := newFakeS3(t)
	fake.createStatus = http.StatusConflict
	srv := httptest.NewServer(fake)
	defer srv.Close()
	s := newStore(t, testConfig(srv.URL))
	if created, err := s.EnsureBucket(context.Background()); err != nil || created {
		t.Fatalf("EnsureBucket = %v, %v; want no error", created, err)
	}
}

func TestEnsureBucketReportsFailures(t *testing.T) {
	fake := newFakeS3(t)
	srv := httptest.NewServer(fake)
	defer srv.Close()
	s := newStore(t, testConfig(srv.URL))

	fake.heads["/"+testBucket] = http.StatusForbidden
	if _, err := s.EnsureBucket(context.Background()); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("a bucket that refuses must fail: %v", err)
	}
	if len(fake.buckets) != 0 {
		t.Fatal("must not create a bucket it cannot see")
	}

	delete(fake.heads, "/"+testBucket)
	fake.createStatus = http.StatusForbidden
	if _, err := s.EnsureBucket(context.Background()); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("a refused create must fail: %v", err)
	}
}

func TestSetCORSAllowsTheOriginsToUseSignedLinks(t *testing.T) {
	fake := newFakeS3(t)
	srv := httptest.NewServer(fake)
	defer srv.Close()
	s := newStore(t, testConfig(srv.URL))

	if err := s.SetCORS(context.Background(), []string{"http://192.168.1.5:24680", "https://app.example.com"}); err != nil {
		t.Fatal(err)
	}
	body := fake.cors["/"+testBucket]
	for _, want := range []string{
		"<AllowedOrigin>http://192.168.1.5:24680</AllowedOrigin>", "<AllowedOrigin>https://app.example.com</AllowedOrigin>",
		"<AllowedMethod>GET</AllowedMethod>", "<AllowedMethod>PUT</AllowedMethod>", "<AllowedMethod>HEAD</AllowedMethod>",
		"<AllowedHeader>*</AllowedHeader>", "<ExposeHeader>ETag</ExposeHeader>", "<MaxAgeSeconds>3600</MaxAgeSeconds>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("CORS body lacks %s: %s", want, body)
		}
	}
}

func TestSetCORSReportsFailures(t *testing.T) {
	fake := newFakeS3(t)
	fake.corsStatus = http.StatusForbidden
	srv := httptest.NewServer(fake)
	defer srv.Close()
	s := newStore(t, testConfig(srv.URL))
	if err := s.SetCORS(context.Background(), []string{"http://localhost:24680"}); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("a refused rule must fail: %v", err)
	}
	if err := s.SetCORS(context.Background(), nil); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("no origins must be invalid: %v", err)
	}
}
