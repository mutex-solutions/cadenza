package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// An agent that knows the hash and size of a hidden artifact's file asks
// to upload it, posts it into its own thread, then
// downloads it from there. The upload answer must not reveal the file, the
// post must be refused, and the download must fail.
func TestFileLaunderingFails(t *testing.T) {
	g := newGuarded(t)
	g.mustCall(t, "POST", "/api/v1/access/level", g.owner, spec.AccessLevelInput{Level: spec.LevelOwnWork}, nil)
	ref := media.FileRef{SHA256: g.file, Size: int64(len("pixels")), Type: media.TypeWebP, Name: "shot.webp"}
	for _, key := range []string{g.intruder, g.sessionOnVM0(t)} {
		var up spec.UploadResponse
		g.mustCall(t, "POST", "/api/v1/uploads", key, spec.UploadRequest{Files: []media.FileRef{ref}}, &up)
		if len(up.Existing) != 0 || len(up.Uploads) != 1 {
			t.Fatalf("the upload answer reveals the file: %+v", up)
		}
		in := spec.ShowInput{Title: "mine", NewThread: true, RetryID: "launder-" + key[len(key)-6:], Attachments: []spec.Attachment{{File: &ref}}}
		code, e := g.call(t, "POST", "/api/v1/posts", key, in, nil)
		if code != http.StatusBadRequest || e.Kind != "invalid" {
			t.Fatalf("posting someone else's file: %d %+v", code, e)
		}
		if code, _ := g.call(t, "GET", "/api/v1/files/"+g.file, key, nil, nil); code != http.StatusNotFound {
			t.Fatalf("download after the probe: %d", code)
		}
	}
	// The author still reposts its own file, and a fresh file still posts.
	g.mustCall(t, "POST", "/api/v1/posts", g.author, spec.ShowInput{Title: "again", NewThread: true, RetryID: "again",
		Attachments: []spec.Attachment{{File: &ref}}}, nil)
	data := []byte("fresh pixels")
	fresh := media.FileRef{SHA256: sha(string(data)), Size: int64(len(data)), Type: media.TypeWebP, Name: "new.webp"}
	var up spec.UploadResponse
	g.mustCall(t, "POST", "/api/v1/uploads", g.intruder, spec.UploadRequest{Files: []media.FileRef{fresh}}, &up)
	g.Blobs.Put(fresh.SHA256, data)
	g.mustCall(t, "POST", "/api/v1/posts", g.intruder, spec.ShowInput{Title: "fresh", NewThread: true, RetryID: "fresh",
		Attachments: []spec.Attachment{{File: &fresh}}}, nil)
}

// With Agents' access at "Own work", a session whose file has the same bytes
// as another session's posts it all the same: its CLI uploads them, which
// shows it holds the file. Later posts of it need no upload.
func TestSameBytesFromAnotherSessionPost(t *testing.T) {
	g := newGuarded(t)
	g.mustCall(t, "POST", "/api/v1/access/level", g.owner, spec.AccessLevelInput{Level: spec.LevelOwnWork}, nil)
	data := []byte("pixels")
	ref := media.FileRef{SHA256: g.file, Size: int64(len(data)), Type: media.TypeWebP, Name: "shot.webp"}
	for _, key := range []string{g.intruder, g.sessionOnVM0(t)} {
		var up spec.UploadResponse
		g.mustCall(t, "POST", "/api/v1/uploads", key, spec.UploadRequest{Files: []media.FileRef{ref}}, &up)
		if len(up.Existing) != 0 || len(up.Uploads) != 1 {
			t.Fatalf("another session's file must look new: %+v", up)
		}
		g.Blobs.Put(ref.SHA256, data)
		for _, retry := range []string{"same-1-", "same-2-"} {
			in := spec.ShowInput{Title: "mine too", NewThread: true, RetryID: retry + key[len(key)-6:], Attachments: []spec.Attachment{{File: &ref}}}
			g.mustCall(t, "POST", "/api/v1/posts", key, in, nil)
		}
		g.mustCall(t, "POST", "/api/v1/uploads", key, spec.UploadRequest{Files: []media.FileRef{ref}}, &up)
		if len(up.Existing) != 1 || len(up.Uploads) != 0 {
			t.Fatalf("its own upload needs no second one: %+v", up)
		}
		if code, _ := g.call(t, "GET", "/api/v1/artifacts/"+g.hidden, key, nil, nil); code == http.StatusOK {
			t.Fatal("posting the same bytes opened the hidden artifact")
		}
	}
}

func (g *guarded) sessionOnVM0(t *testing.T) string {
	key, _ := g.Session(t, g.vm0, "probe")
	return key
}
