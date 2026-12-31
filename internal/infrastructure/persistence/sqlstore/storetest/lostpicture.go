package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// testLostDrawingPicture: a drawing without its picture gets the one of the
// newest version up to the one read, never of a later one.
func testLostDrawingPicture(t *testing.T, s Store) {
	machine, session := seed(t, s)
	actor := library.Actor{Owner: owner, MachineID: machine, SessionID: session}
	w := newFileWorld(s)
	scene, first, second := w.stored(t, "scene"), w.stored(t, "first"), w.stored(t, "second")
	scene.Name, scene.Type = "map.excalidraw", media.TypeOctetStream
	first.Name = "drawing-" + scene.SHA256 + ".png"
	second.Name = first.Name

	th := library.NewThread(actor, "Trip", t0)
	versions := [][]media.FileRef{{scene}, {scene}, {scene}, {scene, first}, {scene}, {scene, second}, {scene}}
	th.NextSeq = len(versions) + 1
	must(t, s.Library().CreateThread(ctx, th))
	for i, files := range versions {
		p := &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: th.ID, Seq: i + 1, SessionID: session, RetryID: kernel.NewID("r"),
			Summary: "text", SummaryHTML: `<img src="cadenza-file:` + scene.SHA256 + `">`, CreatedAt: t0}
		for j := range files {
			p.Attachments = append(p.Attachments, library.Attachment{Index: j, File: &files[j]})
			p.Files = append(p.Files, files[j].SHA256)
		}
		must(t, s.Library().CreatePost(ctx, p))
	}

	pictureOf := func(files []media.FileRef) string {
		if len(files) < 2 {
			return ""
		}
		return files[1].SHA256
	}
	for version, want := range map[int]string{
		3: "", 4: first.SHA256, 5: first.SHA256, 6: second.SHA256, 7: second.SHA256, 0: second.SHA256,
	} {
		snap, err := w.lib.Snapshot(ctx, owner, th.ID, version)
		must(t, err)
		out, err := w.lib.Export(ctx, owner, th.ID, version)
		must(t, err)
		if copied, exported := pictureOf(snap.Files), pictureOf(out.Files); copied != want || exported != want {
			t.Errorf("version %d has picture %q as a copy and %q as a file, want %q", version, copied, exported, want)
		}
	}
}
