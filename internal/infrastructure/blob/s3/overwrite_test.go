package s3

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// memRecords is a files.Repo in memory, keyed by owner and sha.
type memRecords struct {
	recs    map[string]files.Record
	uploads map[string]bool
	grants  map[string][]files.Grant
}

func ownerKey(owner kernel.OwnerID, sha string) string { return string(owner) + sha }

func (m *memRecords) CopyRecords(ctx context.Context, owner kernel.OwnerID, hashes []string) (map[string]files.CopyRecord, error) {
	out := map[string]files.CopyRecord{}
	for _, h := range hashes {
		if r, err := m.GetFile(ctx, owner, h); err == nil {
			pending, _ := m.DeletionPending(ctx, h)
			out[h] = files.CopyRecord{Record: *r, Pending: pending}
		}
	}
	return out, nil
}

func (m *memRecords) GetFile(_ context.Context, owner kernel.OwnerID, sha string) (*files.Record, error) {
	r, ok := m.recs[ownerKey(owner, sha)]
	if !ok {
		return nil, kernel.NotFound("file not found")
	}
	return &r, nil
}

func (m *memRecords) FileHolders(context.Context, string) (int, error) { return 0, nil }
func (m *memRecords) MarkDeletion(context.Context, string) error       { return nil }
func (m *memRecords) FilesNamed(context.Context, []string) (map[string]bool, error) {
	return nil, nil
}
func (m *memRecords) ClearDeletion(context.Context, string) error           { return nil }
func (m *memRecords) DeletionPending(context.Context, string) (bool, error) { return false, nil }

func (m *memRecords) KeepSharp(context.Context, kernel.OwnerID) (bool, error) { return false, nil }
func (m *memRecords) SetKeepSharp(context.Context, kernel.OwnerID, bool, time.Time) error {
	return nil
}

func (m *memRecords) SaveFile(_ context.Context, r *files.Record) error {
	if m.recs == nil {
		m.recs = map[string]files.Record{}
	}
	if _, ok := m.recs[ownerKey(r.Owner, r.SHA256)]; !ok {
		m.recs[ownerKey(r.Owner, r.SHA256)] = *r
	}
	return nil
}

func (m *memRecords) RecordUpload(_ context.Context, owner kernel.OwnerID, sha, session string, _ time.Time) error {
	if m.uploads == nil {
		m.uploads = map[string]bool{}
	}
	m.uploads[ownerKey(owner, sha)+session] = true
	return nil
}

func (m *memRecords) GrantUpload(_ context.Context, owner kernel.OwnerID, sha string, g files.Grant, _, _ time.Time) error {
	if m.grants == nil {
		m.grants = map[string][]files.Grant{}
	}
	m.grants[ownerKey(owner, sha)] = append(m.grants[ownerKey(owner, sha)], g)
	return nil
}

func (m *memRecords) UploadGrants(_ context.Context, owner kernel.OwnerID, sha string, _ time.Time) ([]files.Grant, error) {
	return m.grants[ownerKey(owner, sha)], nil
}

func (m *memRecords) UploadOpen(context.Context, string, time.Time) (bool, error) { return false, nil }

func (m *memRecords) UnfinishedBytes(context.Context, kernel.OwnerID, time.Time) (int64, error) {
	return 0, nil
}

func (m *memRecords) GrantedBytes(context.Context, kernel.OwnerID, time.Time) (int64, error) {
	return 0, nil
}

func (m *memRecords) UploadGrantTime(context.Context, kernel.OwnerID, time.Time, int) (time.Time, error) {
	return time.Time{}, nil
}

func (m *memRecords) DropUploadGrants(context.Context, time.Time) (int64, error) { return 0, nil }

func (m *memRecords) ConsumeUploadGrant(_ context.Context, owner kernel.OwnerID, sha, uploadID string) error {
	key := ownerKey(owner, sha)
	m.grants[key] = slices.DeleteFunc(m.grants[key], func(g files.Grant) bool { return g.UploadID == uploadID })
	return nil
}

func (m *memRecords) FileUse(_ context.Context, owner kernel.OwnerID, sha, session string) (files.Use, error) {
	r, ok := m.recs[ownerKey(owner, sha)]
	if !ok {
		return files.Use{}, nil
	}
	return files.Use{Stored: true, Size: r.Size, Mine: m.uploads[ownerKey(owner, sha)+session]}, nil
}

// put sends data through a signed upload.
func put(t *testing.T, up files.Upload, data []byte) {
	t.Helper()
	req, _ := http.NewRequest(up.Method, up.URL, bytes.NewReader(data))
	for k, v := range up.Headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %v %v", resp, err)
	}
	resp.Body.Close()
}

// With CADENZA_S3_CHECKSUM=none the store takes any bytes under a key. An
// agent that knows a stored file's hash gets an upload that looks like any
// other, but it goes to a spare key: it can't replace the file, and the
// answer doesn't say the file is stored. Confirming counts only the file's
// real bytes, and the spare key is removed.
func TestChecksumNoneNeverOverwritesAStoredFile(t *testing.T) {
	fake := newFakeS3(t)
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := testConfig(srv.URL)
	cfg.ChecksumMode = ChecksumNone
	store := newStore(t, cfg)
	svc := files.NewService(&memRecords{recs: map[string]files.Record{}, uploads: map[string]bool{}, grants: map[string][]files.Grant{}}, store, kernel.NewFakeClock(time.Now()))
	ctx := context.Background()

	data := []byte("the owner's report")
	ref := media.FileRef{SHA256: shaHex(data), Size: int64(len(data)), Type: media.TypePDF, Name: "r.pdf"}
	first, err := svc.PrepareAgentUpload(ctx, "o_1", "s_author", []media.FileRef{ref})
	if err != nil || len(first.Uploads) != 1 {
		t.Fatalf("first upload: %+v, %v", first, err)
	}
	put(t, first.Uploads[0], data)
	must(t, svc.ConfirmAgent(ctx, "o_1", "s_author", []media.FileRef{ref}))
	key := "/" + testBucket + "/" + media.ObjectKey(ref.SHA256)

	// The owner's other session and another account get the same answer.
	for _, owner := range []kernel.OwnerID{"o_1", "o_2"} {
		again, err := svc.PrepareAgentUpload(ctx, owner, "s_attacker", []media.FileRef{ref})
		if err != nil || len(again.Uploads) != 1 || len(again.Existing) != 0 {
			t.Fatalf("%s: %+v, %v: the answer must look like a new file's", owner, again, err)
		}
		if u := again.Uploads[0].URL; strings.Contains(u, media.ObjectKey(ref.SHA256)) || !strings.Contains(u, "/staged/") {
			t.Fatalf("%s got an upload to the stored file's own key", owner)
		}
		if owner == "o_2" {
			put(t, again.Uploads[0], []byte("other bytes, same size"[:len(data)]))
		}
	}
	if !bytes.Equal(fake.objects[key], data) {
		t.Fatal("the stored file was replaced")
	}
	if err := svc.ConfirmAgent(ctx, "o_2", "s_attacker", []media.FileRef{ref}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("other bytes confirmed: %v", err)
	}
	// The real bytes from another account are deduplicated, not stored twice.
	up, err := svc.PrepareUpload(ctx, "o_3", []media.FileRef{ref})
	if err != nil || len(up.Uploads) != 1 {
		t.Fatalf("o_3: %+v, %v", up, err)
	}
	put(t, up.Uploads[0], data)
	must(t, svc.Confirm(ctx, "o_3", []media.FileRef{ref}))
	noStagedKeys(t, fake)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func noStagedKeys(t *testing.T, fake *fakeS3) {
	t.Helper()
	for path := range fake.objects {
		if strings.Contains(path, "/staged/") {
			t.Fatalf("spare key %s left behind", path)
		}
	}
}

// With checksums off, a new upload's bytes are kept only if they have the
// hash they were sent under, so nobody can park other bytes under a hash.
func TestChecksumNoneChecksNewUploads(t *testing.T) {
	fake := newFakeS3(t)
	srv := httptest.NewServer(fake)
	defer srv.Close()
	cfg := testConfig(srv.URL)
	cfg.ChecksumMode = ChecksumNone
	svc := files.NewService(&memRecords{}, newStore(t, cfg), kernel.NewFakeClock(time.Now()))
	ctx := context.Background()
	data := []byte("real bytes")
	ref := media.FileRef{SHA256: shaHex(data), Size: int64(len(data)), Type: media.TypePDF, Name: "r.pdf"}
	up, err := svc.PrepareUpload(ctx, "o_1", []media.FileRef{ref})
	if err != nil {
		t.Fatal(err)
	}
	put(t, up.Uploads[0], []byte("fake bytes"))
	if err := svc.Confirm(ctx, "o_1", []media.FileRef{ref}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("other bytes confirmed: %v", err)
	}
	if _, ok := fake.objects["/"+testBucket+"/"+media.ObjectKey(ref.SHA256)]; ok {
		t.Fatal("the wrong bytes were kept under the hash")
	}
}
