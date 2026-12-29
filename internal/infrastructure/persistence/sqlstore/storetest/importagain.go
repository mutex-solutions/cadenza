package storetest

// An import into an account that has some of what the export holds: files and
// versions of templates and blocks that are there take no more room.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// smallBlock is a block of 56 bytes.
const smallBlock = `{"name":"late-card","fields":[],"html":"Hi","sample":{}}`

const smallTemplate = `{"name":"day-report","use_for":"Reports","guide":"Name the day","slots":[{"block":"text","name":"day","required":true}],"example":{"day":"Friday"}}`

// define saves versions of a template or block with these definitions and uses
// the last.
func define(t *testing.T, s Store, who kernel.OwnerID, kind, name string, definitions ...string) {
	t.Helper()
	must(t, s.Catalog().Change(ctx, who, func(c catalogdomain.Writer) error {
		for i, text := range definitions {
			v := &catalogdomain.Stored{Owner: who, Name: name, Version: i + 1, Source: "owner", Definition: json.RawMessage(text), CreatedAt: t0}
			create := c.CreateBlock
			if kind == "template" {
				create = c.CreateTemplate
			}
			if err := create(ctx, v); err != nil {
				return err
			}
		}
		return c.PutHead(ctx, who, catalogdomain.Head{Kind: kind, Name: name, Use: len(definitions), Created: t0.UnixMilli()})
	}))
}

// openedText adds an opened artifact of 8 bytes, or the attachment's more.
func openedText(t *testing.T, s Store, who kernel.OwnerID, attached ...library.Attachment) {
	t.Helper()
	th, err := library.NewOwnerArtifact(who, librarydomain.KindUpload, "Opened", t0)
	must(t, err)
	must(t, s.Library().CreateThread(ctx, th))
	post := kernel.NewID("p")
	must(t, s.Library().CreatePost(ctx, &library.Post{ID: post, Owner: who, ThreadID: th.ID, Seq: 1, RetryID: post,
		Summary: "four", SummaryHTML: "four", CreatedAt: t0, Attachments: attached}))
	must(t, s.Settings().SetSetting(ctx, "file_origin:"+string(who)+":"+th.ID, "{}"))
}

// handedOver is what an account that fill filled exports; the account is
// deleted then, so its artifacts can come in here.
func (w *fileWorld) handedOver(t *testing.T, who kernel.OwnerID, fill func(kernel.OwnerID)) []byte {
	t.Helper()
	exporter(t, w.s, who)
	fill(who)
	svc := w.limited(0, &byteBlobs{})
	var out bytes.Buffer
	must(t, svc.Export(ctx, who, &out))
	must(t, svc.DeleteSelf(ctx, who, string(who)+"@example.com"))
	return out.Bytes()
}

// restart empties the account, and imports first into it when there is one.
func (w *fileWorld) restart(t *testing.T, first []byte) {
	t.Helper()
	must(t, w.limited(0, &byteBlobs{}).DeleteSelf(ctx, owner, "ana@example.com"))
	w.member(t)
	if first != nil {
		must(t, importOf(w.limited(0, &byteBlobs{objs: map[string]string{}}), first))
	}
}

func usageNow(t *testing.T, s Store) account.Usage {
	t.Helper()
	u, err := s.Account().Usage(ctx, owner)
	must(t, err)
	return u
}

func wantNoRoom(t *testing.T, what string, err error) {
	t.Helper()
	if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "this would exceed the storage limit") {
		t.Errorf("%s: %v, want it refused for its storage", what, err)
	}
}

// A version the account has is not counted again, one it lacks once, beside all
// that is stored. The opened text is held to the limit without the
// definitions, as opening a file is.
func testImportSkipsStoredDefinitions(t *testing.T, s Store) {
	w := newFileWorld(s)
	w.member(t)
	for _, tc := range []struct{ kind, name, text string }{
		{"block", "late-card", smallBlock},
		{"template", "day-report", smallTemplate},
	} {
		has := int64(len(tc.text))
		later := strings.Replace(tc.text, `"name":"`, `"name": "`, 1) // a byte longer
		var filled []library.Attachment
		if tc.kind == "template" {
			filled = []library.Attachment{{Template: tc.name, Version: 1, Data: json.RawMessage(`{"day":"Monday"}`), View: json.RawMessage(`{}`)}}
		}
		first := w.handedOver(t, "o_first", func(who kernel.OwnerID) { define(t, s, who, tc.kind, tc.name, tc.text) })
		same := w.handedOver(t, "o_same", func(who kernel.OwnerID) {
			define(t, s, who, tc.kind, tc.name, tc.text)
			openedText(t, s, who, filled...)
		})
		more := w.handedOver(t, "o_more", func(who kernel.OwnerID) {
			define(t, s, who, tc.kind, tc.name, tc.text, later)
			openedText(t, s, who, filled...)
		})

		w.restart(t, first)
		if u := usageNow(t, s); u.Bytes != has || u.Definitions != has {
			t.Fatalf("%s: the account stores %+v, want one definition of %d bytes", tc.kind, u, has)
		}
		// Without a limit: what the import adds, and the stored version draws.
		must(t, importOf(w.limited(0, &byteBlobs{}), same))
		u := usageNow(t, s)
		opened := u.Bytes - has
		if u.Definitions != has || (tc.kind == "block" && opened != 8) {
			t.Fatalf("%s: with the opened artifact the account stores %+v", tc.kind, u)
		}
		if tc.kind == "template" {
			wantDrawn(t, s, "Monday")
		}

		wantTextHeldAlone(t, w, tc.kind, first, same, u)
		wantNewVersionHeld(t, w, tc.kind, first, more, account.Usage{Bytes: has + int64(len(later)) + opened, Definitions: has + int64(len(later))})
	}
}

// wantTextHeldAlone checks that the export same, whose one definition
// came in with first, goes in where opening its text by hand would,
// whether or not the definition is over the limit. After it the account stores u.
func wantTextHeldAlone(t *testing.T, w *fileWorld, kind string, first, same []byte, u account.Usage) {
	t.Helper()
	opened := u.Bytes - u.Definitions
	for _, most := range []int64{opened - 1, opened, u.Bytes - 1, u.Bytes} {
		w.restart(t, first)
		svc := w.limited(most, &byteBlobs{})
		alike := svc.AllowBytes(ctx, owner, opened)
		err := importOf(svc, same)
		if most < opened {
			wantNoRoom(t, fmt.Sprintf("%s: %d bytes of text with a limit of %d", kind, opened, most), err)
		} else if err != nil || usageNow(t, w.s) != u {
			t.Errorf("%s: a limit of %d: %v, and the account stores %+v, want %+v", kind, most, err, usageNow(t, w.s), u)
		}
		if (alike == nil) != (err == nil) {
			t.Errorf("%s: a limit of %d: opening it by hand: %v, importing it: %v", kind, most, alike, err)
		}
	}
}

// wantNewVersionHeld checks that a new version in the export more needs its room
// beside the stored one, once. After it the account stores want.
func wantNewVersionHeld(t *testing.T, w *fileWorld, kind string, first, more []byte, want account.Usage) {
	t.Helper()
	w.restart(t, first)
	before := usageNow(t, w.s)
	wantNoRoom(t, kind+": a new version with a byte too little", importOf(w.limited(want.Definitions-1, &byteBlobs{}), more))
	if got := usageNow(t, w.s); got != before {
		t.Errorf("%s: a refused import left %+v, before it %+v", kind, got, before)
	}
	must(t, importOf(w.limited(want.Definitions, &byteBlobs{}), more))
	if got := usageNow(t, w.s); got.Definitions != want.Definitions || got.Bytes != want.Bytes {
		t.Errorf("%s: the account stores %+v, want %+v", kind, got, want)
	}
}

// wantDrawn checks that the owner's one filled template shows text.
func wantDrawn(t *testing.T, s Store, text string) {
	t.Helper()
	for _, row := range export(t, s, owner)["attachments"] {
		if view, _ := row["view"].(string); strings.Contains(view, text) {
			return
		}
	}
	t.Errorf("the imported artifact doesn't show %q", text)
}

// A file the account has takes no more room, also in the look at the export's
// declared sizes before its rows are read.
func testImportSkipsStoredFiles(t *testing.T, s Store) {
	w := newFileWorld(s)
	w.member(t)
	old, late := w.stored(t, "old photo"), w.stored(t, "new photo")
	from := &byteBlobs{objs: map[string]string{old.SHA256: "old photo", late.SHA256: "new photo"}}
	var both bytes.Buffer
	must(t, w.limited(0, from).Export(ctx, owner, &both))
	keep := func(refs ...media.FileRef) {
		t.Helper()
		w.restart(t, nil)
		for _, ref := range refs {
			must(t, s.Files().SaveFile(ctx, &files.Record{Owner: owner, SHA256: ref.SHA256, Size: ref.Size, Type: ref.Type, Name: ref.Name, CreatedAt: t0}))
		}
	}
	to := &byteBlobs{objs: map[string]string{old.SHA256: "old photo"}}
	keep(old)
	wantNoRoom(t, "one new file with a byte too little", importOf(w.limited(old.Size+late.Size-1, to), both.Bytes()))
	if u := usageNow(t, s); u.Bytes != old.Size {
		t.Errorf("a refused import left %+v", u)
	}
	for range 2 { // the second adds nothing
		must(t, importOf(w.limited(old.Size+late.Size, to), both.Bytes()))
		if u := usageNow(t, s); u.Bytes != old.Size+late.Size {
			t.Errorf("the account stores %+v, want both files once", u)
		}
	}
}

// The same export twice. One with files, templates and blocks adds nothing the
// second time and is taken; one with artifacts is refused, as its artifacts are
// here. Either way the account stays as it was.
func testImportTwice(t *testing.T, s Store) {
	w := newFileWorld(s)
	whole := w.oneOfEverything(t, "text", "")
	w.restart(t, nil)
	photo := w.stored(t, "old photo")
	define(t, s, owner, "block", "late-card", smallBlock)
	define(t, s, owner, "template", "day-report", smallTemplate)
	var kept bytes.Buffer
	must(t, w.limited(0, &byteBlobs{objs: map[string]string{photo.SHA256: "old photo"}}).Export(ctx, owner, &kept))

	for _, tc := range []struct {
		name  string
		file  []byte
		again bool // whether it is taken again
	}{{"without artifacts", kept.Bytes(), true}, {"whole", whole, false}} {
		blobs := &byteBlobs{objs: map[string]string{}}
		w.restart(t, tc.file)
		after := usageNow(t, s)
		for _, most := range []int64{0, max(after.Bytes-after.Definitions, after.Definitions), after.Bytes} {
			w.restart(t, nil)
			svc := w.limited(most, blobs)
			must(t, importOf(svc, tc.file))
			err := importOf(svc, tc.file)
			if (err == nil) != tc.again || (most == 0 && !tc.again && !kernel.Is(err, kernel.KindConflict)) {
				t.Errorf("%s, limit %d: again: %v, want it taken: %v", tc.name, most, err, tc.again)
			}
			if got := usageNow(t, s); got != after {
				t.Errorf("%s, limit %d: twice the account stores %+v, once %+v", tc.name, most, got, after)
			}
		}
	}
}

// Two imports at once that bring the same block and a file each: both find the
// block missing before either writes, and only the first adds it. The limit
// has room for the block once.
func testImportsBringOneBlock(t *testing.T, s Store) {
	w := newFileWorld(s)
	exports := make([][]byte, 2)
	for i, who := range []kernel.OwnerID{"o_first", "o_second"} {
		exports[i] = w.handedOver(t, who, func(who kernel.OwnerID) {
			define(t, s, who, "block", "late-card", smallBlock)
			openedText(t, s, who)
		})
	}
	w.member(t)
	const block, text = int64(len(smallBlock)), 8
	for _, tc := range []struct {
		name string
		most int64
		done int
	}{{"room for the block and both texts", block + 2*text, 2}, {"a byte too little for the block", block - 1, 0}} {
		w.restart(t, nil)
		var mu sync.Mutex
		arrived, both := 0, make(chan struct{})
		archive := beforeImport{s.Archive(), func() {
			mu.Lock()
			if arrived++; arrived == len(exports) {
				close(both)
			}
			mu.Unlock()
			<-both
		}}
		errs := make([]error, len(exports))
		var done sync.WaitGroup
		for i, file := range exports {
			svc := account.NewService(account.Deps{Store: s.Account(), Clock: w.clock, Blobs: &byteBlobs{}, Renderer: plainText{},
				Archive: archive, Sweeper: files.NewDropper(s.Files(), w.blobs), Config: account.Config{DefaultQuota: account.Quota{MaxBytes: tc.most}}})
			done.Go(func() { errs[i] = importOf(svc, file) })
		}
		done.Wait()
		in := 0
		for _, err := range errs {
			if err == nil {
				in++
			} else {
				wantNoRoom(t, tc.name, err)
			}
		}
		want := int64(0)
		if tc.done > 0 {
			want = block + int64(tc.done)*text
		}
		if got := usageNow(t, s); in != tc.done || got.Bytes != want {
			t.Errorf("%s: %d of two went in (%v) and the account stores %+v, want %d and %d bytes", tc.name, in, errs, got, tc.done, want)
		}
	}
}
