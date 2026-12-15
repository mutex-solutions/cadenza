package s3

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// memRecords is a files.Repo in memory.
type memRecords struct {
	recs    map[string]files.Record
	uploads map[string]bool
	grants  map[string]int64
}

func (m *memRecords) GetFile(_ context.Context, _ kernel.OwnerID, sha string) (*files.Record, error) {
	r, ok := m.recs[sha]
	if !ok {
		return nil, kernel.NotFound("file not found")
	}
	return &r, nil
}

func (m *memRecords) FileHolders(context.Context, string) (int, error) { return 0, nil }

func (m *memRecords) SaveFile(_ context.Context, r *files.Record) error {
	m.recs[r.SHA256] = *r
	return nil
}

func (m *memRecords) RecordUpload(_ context.Context, _ kernel.OwnerID, sha, session string, _ time.Time) error {
	m.uploads[sha+session] = true
	return nil
}

func (m *memRecords) GrantUpload(_ context.Context, _ kernel.OwnerID, sha string, size int64, _, _ time.Time) error {
	m.grants[sha] = size
	return nil
}

func (m *memRecords) UploadGrant(_ context.Context, _ kernel.OwnerID, sha string, _ time.Time) (int64, error) {
	size, ok := m.grants[sha]
	if !ok {
		return 0, kernel.NotFound("no upload grant")
	}
	return size, nil
}

func (m *memRecords) FileUse(_ context.Context, _ kernel.OwnerID, sha, session string) (files.Use, error) {
	r, ok := m.recs[sha]
	if !ok {
		return files.Use{}, nil
	}
	return files.Use{Stored: true, Size: r.Size, Mine: m.uploads[sha+session]}, nil
}

// With CADENZA_S3_CHECKSUM=none the store takes any bytes under a key, so an
// agent that knows a stored file's hash must not get an upload link for it:
// it could replace the file with anything of the same size. It is told the
// file exists instead.
func TestChecksumNoneNeverSignsAPutForAStoredFile(t *testing.T) {
	fake := newFakeS3(t)
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := testConfig(srv.URL)
	cfg.ChecksumMode = ChecksumNone
	store := newStore(t, cfg)
	svc := files.NewService(&memRecords{recs: map[string]files.Record{}, uploads: map[string]bool{}, grants: map[string]int64{}}, store, kernel.NewFakeClock(time.Now()))
	ctx := context.Background()

	data := []byte("the owner's report")
	ref := media.FileRef{SHA256: shaHex(data), Size: int64(len(data)), Type: media.TypePDF, Name: "r.pdf"}
	first, err := svc.PrepareAgentUpload(ctx, "o_1", "s_author", []media.FileRef{ref})
	if err != nil || len(first.Uploads) != 1 {
		t.Fatalf("first upload: %+v, %v", first, err)
	}
	req, _ := http.NewRequest(first.Uploads[0].Method, first.Uploads[0].URL, bytes.NewReader(data))
	for k, v := range first.Uploads[0].Headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %v %v", resp, err)
	}
	resp.Body.Close()
	if err := svc.ConfirmAgent(ctx, "o_1", "s_author", []media.FileRef{ref}); err != nil {
		t.Fatal(err)
	}

	again, err := svc.PrepareAgentUpload(ctx, "o_1", "s_attacker", []media.FileRef{ref})
	if err != nil || len(again.Uploads) != 0 || len(again.Existing) != 1 {
		t.Fatalf("another session asking for the stored hash got %+v, %v: an upload link would let it overwrite the file", again, err)
	}
}
