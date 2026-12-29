package files

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// An agent learns nothing from a hash: a stored file it didn't post first
// gets a signed upload like a new one, whatever size it claims.
func TestPrepareAndConfirmAgentUpload(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	uploadAs(t, s, blobs, "o_1", ref(shaA, 10))
	if err := s.Confirm(ctx, "o_1", []media.FileRef{ref(shaA, 10)}); err != nil { // someone else's file
		t.Fatal(err)
	}
	for _, size := range []int64{10, 11} {
		out, err := s.PrepareAgentUpload(ctx, "o_1", "s_1", []media.FileRef{ref(shaA, size)})
		if err != nil || len(out.Existing) != 0 || len(out.Uploads) != 1 {
			t.Fatalf("size %d: another's stored file must look new: %+v, %v", size, out, err)
		}
	}
	if use, _ := s.FileUse(ctx, "o_1", shaA, "s_1"); !use.Stored || use.Mine {
		t.Fatalf("someone else's file: %+v", use)
	}
}

// The session whose post confirms a file first is its uploader; only it
// sees the file as existing.
func TestFirstPosterIsTheUploader(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	if _, err := s.PrepareAgentUpload(ctx, "o_1", "s_1", []media.FileRef{ref(shaB, 5)}); err != nil {
		t.Fatal(err)
	}
	blobs.put(shaB, 5) // s_1 put new bytes through its grant
	if err := s.ConfirmAgent(ctx, "o_1", "s_1", []media.FileRef{ref(shaB, 5)}); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmAgent(ctx, "o_1", "s_2", []media.FileRef{ref(shaB, 5)}); err != nil {
		t.Fatal(err)
	}
	if use, _ := s.FileUse(ctx, "o_1", shaB, "s_1"); !use.Mine || use.Size != 5 {
		t.Fatalf("the first poster is the uploader: %+v", use)
	}
	if use, _ := s.FileUse(ctx, "o_1", shaB, "s_2"); use.Mine {
		t.Fatal("a later poster is not")
	}
	if out, _ := s.PrepareAgentUpload(ctx, "o_1", "s_1", []media.FileRef{ref(shaB, 5)}); len(out.Existing) != 1 {
		t.Fatalf("its own file needs no upload: %+v", out)
	}
	if out, _ := s.PrepareAgentUpload(ctx, "o_1", "s_2", []media.FileRef{ref(shaB, 5)}); len(out.Existing) != 0 {
		t.Fatalf("another session's file is not listed: %+v", out)
	}
}

// A session that uploads bytes the owner already has becomes one of the
// file's uploaders: it holds the file. Asking for the upload alone, or
// putting other bytes, makes it nothing.
func TestReuploadMakesTheSessionAnUploader(t *testing.T) {
	for name, anyHash := range map[string]bool{"a store that checks hashes": false, "a store that takes any bytes": true} {
		t.Run(name, func(t *testing.T) {
			s, _, blobs := newSvc()
			blobs.anyHash = anyHash
			ctx := context.Background()
			want := []byte("the same chart")
			r := media.FileRef{SHA256: hashOf(want), Size: int64(len(want)), Type: media.TypeWebP, Name: "chart.webp"}
			refs := []media.FileRef{r}
			ask := func(session string) UploadResponse {
				t.Helper()
				out, err := s.PrepareAgentUpload(ctx, "o_1", session, refs)
				if err != nil {
					t.Fatal(err)
				}
				return out
			}
			reuploaded := func(session string, want bool, why string) {
				t.Helper()
				if ok, err := s.Reuploaded(ctx, "o_1", session, r); ok != want || err != nil {
					t.Fatalf("%s: %v, %v", why, ok, err)
				}
			}
			ask("s_first")
			blobs.putBytes(r.SHA256, want)
			if err := s.ConfirmAgent(ctx, "o_1", "s_first", refs); err != nil {
				t.Fatal(err)
			}

			reuploaded("s_later", false, "no upload was asked for")
			if out := ask("s_later"); len(out.Uploads) != 1 {
				t.Fatalf("another session's file must look new: %+v", out)
			}
			reuploaded("s_later", false, "asking for an upload is not uploading")
			if anyHash {
				blobs.putBytes(r.SHA256, []byte("other bytes..."))
				reuploaded("s_later", false, "other bytes")
				ask("s_later")
			}
			blobs.putBytes(r.SHA256, want)
			reuploaded("s_later", true, "the same bytes, uploaded again")
			if use, _ := s.FileUse(ctx, "o_1", r.SHA256, "s_later"); !use.Mine {
				t.Fatalf("the session is an uploader now: %+v", use)
			}
			if out := ask("s_later"); len(out.Existing) != 1 {
				t.Fatalf("its next post needs no upload: %+v", out)
			}
			if len(blobs.staged) != 0 {
				t.Fatal("the spare key was left behind")
			}
			reuploaded("s_third", false, "an upload counts once")
		})
	}
}

// On a store that takes any bytes under a hash (S3 with CADENZA_S3_CHECKSUM=
// none), asking for an upload of a stored file gets the same answer as for a
// new file, whoever asks, so it says nothing about what is stored; but the
// upload goes to a spare key, so it can't replace the file. Only the file's
// want bytes confirm, and the owner's own file still needs no upload.
func TestNoOverwriteWithoutStoreChecksums(t *testing.T) {
	s, _, blobs := newSvc()
	blobs.anyHash = true
	ctx := context.Background()
	want := []byte("the owner's report")
	sha := hashOf(want)
	r := media.FileRef{SHA256: sha, Size: int64(len(want)), Type: media.TypePDF, Name: "r.pdf"}
	if _, err := s.PrepareAgentUpload(ctx, "o_1", "s_author", []media.FileRef{r}); err != nil {
		t.Fatal(err)
	}
	blobs.putBytes(sha, want)
	if err := s.ConfirmAgent(ctx, "o_1", "s_author", []media.FileRef{r}); err != nil {
		t.Fatal(err)
	}
	if out, _ := s.PrepareAgentUpload(ctx, "o_1", "s_author", []media.FileRef{r}); len(out.Existing) != 1 {
		t.Fatalf("its own file needs no upload: %+v", out)
	}

	const fresh = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	newFile, err := s.PrepareUpload(ctx, "o_2", []media.FileRef{{SHA256: fresh, Size: r.Size, Type: r.Type, Name: r.Name}})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := s.PrepareUpload(ctx, "o_2", []media.FileRef{r})
	if err != nil || len(stored.Uploads) != 1 || len(stored.Existing) != len(newFile.Existing) {
		t.Fatalf("a stored file must look like a new one: %+v, %v", stored, err)
	}
	blobs.putBytes(sha, []byte("other bytes, same size")[:len(want)])
	if !bytes.Equal(blobs.data[sha], want) {
		t.Fatal("the stored file was replaced")
	}
	if err := s.Confirm(ctx, "o_2", []media.FileRef{r}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("other bytes confirmed: %v", err)
	}
	if len(blobs.staged) != 0 {
		t.Fatal("the spare key was left behind")
	}

	// The want bytes from another account count, deduplicated.
	if _, err := s.PrepareUpload(ctx, "o_2", []media.FileRef{r}); err != nil {
		t.Fatal(err)
	}
	blobs.putBytes(sha, want)
	if err := s.Confirm(ctx, "o_2", []media.FileRef{r}); err != nil {
		t.Fatalf("the want bytes: %v", err)
	}
	if len(blobs.staged) != 0 {
		t.Fatal("the spare key was left behind")
	}
}

// Without store checksums, a new upload is kept only if its bytes have the
// hash: other bytes are dropped, so nobody can park them under someone
// else's hash.
func TestNewUploadCheckedWithoutStoreChecksums(t *testing.T) {
	s, _, blobs := newSvc()
	blobs.anyHash = true
	ctx := context.Background()
	want := []byte("want bytes")
	r := media.FileRef{SHA256: hashOf(want), Size: int64(len(want)), Type: media.TypePDF, Name: "r.pdf"}
	if _, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{r}); err != nil {
		t.Fatal(err)
	}
	blobs.putBytes(r.SHA256, []byte("fake bytes"))
	if err := s.Confirm(ctx, "o_1", []media.FileRef{r}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("other bytes confirmed: %v", err)
	}
	if _, ok := blobs.objects[r.SHA256]; ok {
		t.Fatal("the wrong bytes were kept")
	}
	if _, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{r}); err != nil {
		t.Fatal(err)
	}
	blobs.putBytes(r.SHA256, want)
	if err := s.Confirm(ctx, "o_1", []media.FileRef{r}); err != nil {
		t.Fatalf("the want bytes: %v", err)
	}
}

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Two sessions upload the same new file at the same moment. Storage keeps the
// proof of the last upload only: its session posts at once, whoever posts
// first, and the other one's upload counts once it is made again. A third that
// only asked for an upload gets nothing.
func TestTwoSessionsUploadTheSameFileAtOnce(t *testing.T) {
	for name, firstToPost := range map[string]string{"the overwritten one posts first": "s_a", "the last one posts first": "s_b"} {
		t.Run(name, func(t *testing.T) {
			s, _, blobs := newSvc()
			ctx := context.Background()
			refs := []media.FileRef{ref(shaA, 10)}
			ask := func(session string) string {
				t.Helper()
				if _, err := s.PrepareAgentUpload(ctx, "o_1", session, refs); err != nil {
					t.Fatal(err)
				}
				return blobs.lastUpload[shaA]
			}
			put := func(id string) { blobs.objects[shaA], blobs.proofs = 10, map[string]string{shaA: id} }
			reuploaded := func(session string) bool {
				t.Helper()
				ok, err := s.Reuploaded(ctx, "o_1", session, refs[0])
				if err != nil {
					t.Fatal(err)
				}
				return ok
			}
			a, b := ask("s_a"), ask("s_b")
			ask("s_nothing")
			put(a)
			put(b)
			if firstToPost == "s_a" {
				if err := s.ConfirmAgent(ctx, "o_1", "s_a", refs); !kernel.HasReason(err, kernel.ReasonNotUploaded) {
					t.Fatalf("posted with the other session's upload: %v", err)
				}
			}
			if err := s.ConfirmAgent(ctx, "o_1", "s_b", refs); err != nil {
				t.Fatalf("the first post: %v", err)
			}
			if reuploaded("s_nothing") {
				t.Fatal("asking for an upload is not uploading")
			}
			if reuploaded("s_a") {
				t.Fatal("an overwritten upload can't be told from none")
			}
			put(ask("s_a"))
			if !reuploaded("s_a") {
				t.Fatal("uploaded once more, it counts")
			}
		})
	}
}

// The first post of a file takes only an upload of its own session: having
// asked for one doesn't make another session's, or a person's, its own.
func TestAnAgentsFirstPostTakesOnlyItsOwnUpload(t *testing.T) {
	for _, anyHash := range []bool{false, true} {
		for _, uploader := range []string{"s_other", ""} {
			t.Run(fmt.Sprintf("any hash %v, uploaded by %q", anyHash, uploader), func(t *testing.T) {
				s, _, blobs := newSvc()
				blobs.anyHash = anyHash
				ctx := context.Background()
				data := []byte("the same chart")
				r := ref(hashOf(data), int64(len(data)))
				refs := []media.FileRef{r}
				ask := func(session string) {
					t.Helper()
					var err error
					if session == "" {
						_, err = s.PrepareUpload(ctx, "o_1", refs)
					} else {
						_, err = s.PrepareAgentUpload(ctx, "o_1", session, refs)
					}
					if err != nil {
						t.Fatal(err)
					}
				}
				ask("s_1")
				ask(uploader)
				blobs.putBytes(r.SHA256, data)
				unsized := r
				unsized.Size = 0 // as a post names a preview
				for _, post := range []media.FileRef{r, unsized} {
					if err := s.ConfirmAgent(ctx, "o_1", "s_1", []media.FileRef{post}); !kernel.HasReason(err, kernel.ReasonNotUploaded) {
						t.Fatalf("posted a file it didn't upload: %v", err)
					}
				}
				if use, _ := s.FileUse(ctx, "o_1", r.SHA256, "s_1"); use.Stored {
					t.Fatal("the refused post recorded the file")
				}
				ask("s_1")
				blobs.putBytes(r.SHA256, data)
				if err := s.ConfirmAgent(ctx, "o_1", "s_1", refs); err != nil {
					t.Fatalf("its own upload: %v", err)
				}
			})
		}
	}
}

// Another's request for the same file doesn't end an upload already made.
func TestAskingForAnUploadKeepsAnEarlierOne(t *testing.T) {
	s, _, blobs := newSvc()
	ctx := context.Background()
	refs := []media.FileRef{ref(shaA, 10)}
	uploadAs(t, s, blobs, "o_1", refs[0])
	if _, err := s.PrepareAgentUpload(ctx, "o_1", "s_other", refs); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(ctx, "o_1", refs); err != nil {
		t.Fatalf("the upload was made and then refused: %v", err)
	}
}

func TestUncheckedUploadsAlwaysStageAndPublishCheckedBytes(t *testing.T) {
	for _, existing := range []bool{false, true} {
		s, _, b := newSvc()
		b.anyHash = true
		data := []byte("page")
		r := ref(hashOf(data), 4)
		if existing {
			b.putBytes(r.SHA256, []byte("old!"))
		}
		refs := []media.FileRef{r}
		if _, err := s.PrepareUpload(t.Context(), "o_1", refs); err != nil {
			t.Fatal(err)
		}
		if b.stagedFor[r.SHA256] == "" {
			t.Error("new upload was not staged")
		}
		b.putBytes(r.SHA256, data)
		if err := s.Confirm(t.Context(), "o_1", refs); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b.data[r.SHA256], data) {
			t.Error("confirmed bytes do not match the upload")
		}
	}
}

// Reading an upload back can fail halfway. That is no wrong upload: it stays for the next try.
func TestUploadThatCouldNotBeReadBackStays(t *testing.T) {
	s, _, b := newSvc()
	b.anyHash = true
	data := []byte("page")
	refs := []media.FileRef{ref(hashOf(data), 4)}
	if _, err := s.PrepareUpload(t.Context(), "o_1", refs); err != nil {
		t.Fatal(err)
	}
	b.putBytes(refs[0].SHA256, data)
	b.readBreaks = true
	if err := s.Confirm(t.Context(), "o_1", refs); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("want storage not reachable, got %v", err)
	}
	b.readBreaks = false
	if err := s.Confirm(t.Context(), "o_1", refs); err != nil {
		t.Fatalf("the next try: %v", err)
	}
}
