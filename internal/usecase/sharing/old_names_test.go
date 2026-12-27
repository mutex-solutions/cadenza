package sharing_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/media"
)

func TestReceiveOldFileNames(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AddHostKey(ctx, f.ana, "Home")
	must(t, err)
	k, err := f.Sharing.AuthenticateHostKey(ctx, out.Key)
	must(t, err)
	ref := f.file
	ref.Name = "plan\n\u202e.png"
	if _, err := f.Sharing.IncomingUpload(ctx, k, []media.FileRef{ref}); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"a\x00.png", ".e\u202env", strings.Repeat("x", 255) + "\u2028"} {
		other := ref
		other.Name = bad
		if _, err := f.Sharing.IncomingUpload(ctx, k, []media.FileRef{other}); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	var id, link string
	for version := 1; version <= 2; version++ {
		if version == 2 {
			ref.Name = "id\nrsa"
		}
		in := incoming(sharingdomain.AudiencePublic, "", ref)
		b, _ := json.Marshal(ref)
		in.Content.Post.Attachments[1].Data = view("image", `{"file":`+string(b)+`}`)
		in.Content.Version, in.Origin.Version = version, version
		if version == 1 {
			pub, err := f.Sharing.Receive(ctx, k, in)
			must(t, err)
			id, link = pub.ID, pub.Link
		} else {
			_, err := f.Sharing.ReceiveUpdate(ctx, k, id, in)
			must(t, err)
		}
		c, err := f.Sharing.PublicCopy(ctx, slugOf(link))
		must(t, err)
		want := "plan__.png"
		if version == 2 {
			want = "id+rsa"
		}
		if data := c.Content.Post.Attachments[1].Data; !strings.Contains(string(data), want) {
			t.Errorf("embedded copy %d: %s", version, data)
		}
		if got := c.Content.Post.Attachments[0].File; got.Name != want || got.SHA256 != ref.SHA256 {
			t.Errorf("copy %d: %q", version, got.Name)
		}
	}
	if _, err := f.Files.PrepareUpload(ctx, f.ana, []media.FileRef{ref}); err == nil {
		t.Error("accepted a new upload")
	}
}
