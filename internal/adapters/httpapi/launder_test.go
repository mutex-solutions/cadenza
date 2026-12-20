package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The reviewer's probe: an agent that knows the hash and size of a hidden
// artifact's file asks to upload it, posts it into its own thread, then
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

// sessionOnVM0 starts another session on the author's machine.
func (g *guarded) sessionOnVM0(t *testing.T) string {
	key, _ := g.Session(t, g.vm0, "probe")
	return key
}
