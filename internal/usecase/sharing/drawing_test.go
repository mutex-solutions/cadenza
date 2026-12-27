package sharing_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

type pictureHost struct {
	recordingRemote
	sharing.PageRemote
}

func (h *pictureHost) Can(context.Context, sharing.Conn) (sharing.ShareHostCan, error) {
	can := sharing.ShareHostCan{Drawings: true}
	return can, nil
}

func TestDrawingCopyToOldHost(t *testing.T) {
	f := setup(t)
	put := func(n, typ, b string) media.FileRef { return f.Upload(n, typ, []byte(b)) }
	d := library.DrawingInput{File: put("a.excalidraw", media.TypeOctetStream, `{"type":"excalidraw","elements":[]}`), PNG: put("a.png", media.TypePNG, "pixels"), SVG: put("a.svg", media.TypeOctetStream, "<svg/>"), SVGDark: put("b.svg", media.TypeOctetStream, "<svg><g/></svg>"), Box: []float64{0, 0, 10, 10}}
	v, err := f.Library.NewDrawing(ctx, f.ana, library.UploadArtifactInput{Title: "Map"}, d)
	must(t, err)
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://host.test", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	remote := &recordingRemote{}
	svc := testService(f, f.Store.Sharing(), remote)
	_, err = svc.Publish(ctx, f.ana, v.ArtifactID, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	c := remote.created[0].Content
	if len(remote.files) != 2 || c.Kind != "upload" || c.Post.Attachments[1].File.Drawing != nil || remote.files[1].Ref.Drawing != nil {
		t.Error("sent drawing metadata to old host")
	}
	host := &pictureHost{}
	svc = testService(f, f.Store.Sharing(), host)
	_, err = svc.Publish(ctx, f.ana, v.ArtifactID, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	if len(host.files) != 4 || host.created[0].Content.Post.Attachments[1].File.Drawing == nil {
		t.Error("missing remote pictures")
	}
}

func TestBlockCopyToOldHost(t *testing.T) {
	f := setup(t)
	_, err := f.Catalog.Make(ctx, f.ana, "owner", []byte(`{"name":"week-card","fields":[{"name":"title","type":"text"}],"html":"<b>{{title}}</b>","sample":{"title":"Week"}}`))
	must(t, err)
	v, err := f.Library.NewPage(ctx, f.ana, library.UploadArtifactInput{Title: "Week"}, "week-card", []byte(`{"title":"One"}`))
	must(t, err)
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://host.test", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	remote := &recordingRemote{}
	svc := testService(f, f.Store.Sharing(), remote)
	_, err = svc.Publish(ctx, f.ana, v.ArtifactID, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	c := remote.created[0].Content
	view := c.Post.Attachments[0].Data
	if c.Kind != "post" || len(remote.files) != 1 || remote.files[0].Ref.Block != nil || bytes.Contains(view, []byte(`"block":{`)) || !bytes.Contains(view, []byte(`"webpage"`)) {
		t.Error("old host needs a plain web page")
	}
}
