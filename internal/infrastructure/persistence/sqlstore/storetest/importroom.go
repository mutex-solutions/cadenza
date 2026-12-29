package storetest

// An import is held to the account's storage limit by what the account stores
// once it is in: files, opened texts, templates and blocks.

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func importRoomTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"ImportTakesItsRoom": testImportTakesItsRoom,
		"ImportsShareRoom":   testImportsShareRoom,
	}
}

func importAgainTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"ImportSkipsStoredDefinitions": testImportSkipsStoredDefinitions,
		"ImportSkipsStoredFiles":       testImportSkipsStoredFiles,
		"ImportTwice":                  testImportTwice,
		"ImportsBringOneBlock":         testImportsBringOneBlock,
	}
}

// limited imports with a storage limit of most bytes, 0 for none, and locks of
// its own, as another server on the same database has.
func (w *fileWorld) limited(most int64, b account.Blobs) *account.Service {
	return account.NewService(account.Deps{Store: w.s.Account(), Clock: w.clock, Archive: w.s.Archive(), Blobs: b,
		Sweeper: files.NewDropper(w.s.Files(), w.blobs), Renderer: plainText{}, Config: account.Config{DefaultQuota: account.Quota{MaxBytes: most}}})
}

// exporter makes who an account, if it isn't one yet.
func exporter(t *testing.T, s Store, who kernel.OwnerID) {
	t.Helper()
	if _, err := s.Account().GetAccount(ctx, who); err == nil {
		return
	}
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: who, Email: string(who) + "@example.com", Role: account.RoleMember, CreatedAt: t0}))
}

// importOf adds an export to owner's account.
func importOf(svc *account.Service, file []byte) error {
	_, err := svc.Import(ctx, owner, "", bytes.NewReader(file), int64(len(file)))
	return err
}

// oneOfEverything fills the account with something in every table an export
// carries, and of what takes room: a file, two versions of a block, a template,
// and an opened artifact with text and a filled template. A deleted opened
// artifact doesn't come along.
func (w *fileWorld) oneOfEverything(t *testing.T, opened, definition string) []byte {
	t.Helper()
	w.member(t)
	fillAccount(t, w.s)
	photo := w.stored(t, "old photo")
	w.artifact(t, photo)
	must(t, w.s.Catalog().Change(ctx, owner, func(c catalogdomain.Writer) error {
		for v := 1; v <= 2; v++ {
			if err := c.CreateBlock(ctx, &catalogdomain.Stored{Owner: owner, Name: "week-card", Version: v, Source: "owner", CreatedAt: t0,
				Definition: json.RawMessage(`{"name":"week-card","fields":[],"html":"Tuần` + definition + `","sample":{}}`)}); err != nil {
				return err
			}
		}
		return c.PutHead(ctx, owner, catalogdomain.Head{Kind: "block", Name: "week-card", Use: 2, Created: t0.UnixMilli()})
	}))
	must(t, w.s.Catalog().CreateTemplate(ctx, &catalogdomain.Stored{Owner: owner, Name: "day-report", Version: 1, Source: "owner", CreatedAt: t0,
		Definition: json.RawMessage(`{"name":"day-report","use_for":"Reports","guide":"Name the day","slots":[{"block":"text","name":"day","required":true}],"example":{"day":"Friday"}}`)}))
	c := newContent(t, w.s, owner, "Opened")
	c.post(library.Post{Summary: "Thứ hai " + opened, SummaryHTML: "from another server", Attachments: []library.Attachment{
		{Template: "day-report", Version: 1, Data: json.RawMessage(`{"day":"Thứ sáu"}`), View: json.RawMessage(`{}`)}}})
	must(t, w.s.Settings().SetSetting(ctx, "file_origin:"+string(owner)+":"+c.th.ID, "{}"))
	must(t, w.s.Library().RemoveArtifact(ctx, openedArtifact(t, w.s, owner, "p_deleted"), t0))
	var out bytes.Buffer
	must(t, w.limited(0, &byteBlobs{objs: map[string]string{photo.SHA256: "old photo"}}).Export(ctx, owner, &out))
	return out.Bytes()
}

// What an import counts before it writes is what Usage counts afterwards, to
// the byte. Files and opened texts are held to the limit without the templates
// and blocks, as everywhere: an account within a limit moves to a server with
// the same one.
func testImportTakesItsRoom(t *testing.T, s Store) {
	w := newFileWorld(s)
	for _, long := range []struct{ name, opened, definition string }{
		{"text", strings.Repeat("ế", 2000), ""},
		{"definitions", "", strings.Repeat("ế", 2000)},
	} {
		file := w.oneOfEverything(t, long.opened, long.definition)
		again := func() account.Usage {
			t.Helper()
			u, err := s.Account().Usage(ctx, owner)
			must(t, err)
			must(t, w.limited(0, &byteBlobs{}).DeleteSelf(ctx, owner, "ana@example.com"))
			w.member(t)
			return u
		}
		again()
		must(t, importOf(w.limited(0, &byteBlobs{objs: map[string]string{}}), file))
		after := again()
		rest := after.Bytes - after.Definitions
		if after.Definitions == 0 || rest <= 9 {
			t.Fatalf("%s: the import takes %+v, want a file, texts and definitions", long.name, after)
		}
		need := max(rest, after.Definitions)
		err := importOf(w.limited(need-1, &byteBlobs{objs: map[string]string{}}), file)
		if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "this would exceed the storage limit") {
			t.Errorf("%s: an import of %d bytes with room for %d: %v, want it refused", long.name, need, need-1, err)
		}
		if err != nil {
			u, err := s.Account().Usage(ctx, owner)
			must(t, err)
			if u.Bytes != 0 || u.Artifacts != 0 {
				t.Errorf("%s: a refused import left %+v", long.name, u)
			}
		} else {
			again()
		}
		must(t, importOf(w.limited(need, &byteBlobs{objs: map[string]string{}}), file))
		// Once in, its templates and blocks need room beside all there is.
		wantDefinitionsHeld(t, w, after)
		if got := again(); got != after {
			t.Errorf("%s: with a limit the import takes %+v, without one %+v", long.name, got, after)
		}
		must(t, w.limited(0, &byteBlobs{}).DeleteSelf(ctx, owner, "ana@example.com"))
	}
}

// wantDefinitionsHeld checks that an export of one block goes in only where
// the account's limit has room for it beside what used says it stores.
func wantDefinitionsHeld(t *testing.T, w *fileWorld, used account.Usage) {
	t.Helper()
	const other = kernel.OwnerID("o_block")
	exporter(t, w.s, other)
	text := `{"name":"late-card","fields":[],"html":"Hi","sample":{}}`
	must(t, w.s.Catalog().Change(ctx, other, func(c catalogdomain.Writer) error {
		if err := c.CreateBlock(ctx, &catalogdomain.Stored{Owner: other, Name: "late-card", Version: 1, Source: "owner", Definition: json.RawMessage(text), CreatedAt: t0}); err != nil {
			return err
		}
		return c.PutHead(ctx, other, catalogdomain.Head{Kind: "block", Name: "late-card", Use: 1, Created: t0.UnixMilli()})
	}))
	var out bytes.Buffer
	must(t, w.limited(0, &byteBlobs{}).Export(ctx, other, &out))
	must(t, w.limited(0, &byteBlobs{}).DeleteSelf(ctx, other, string(other)+"@example.com"))
	most := used.Bytes + int64(len(text)) - 1
	if err := importOf(w.limited(most, &byteBlobs{}), out.Bytes()); !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("a block of %d bytes beside %d with a limit of %d: %v, want it refused", len(text), used.Bytes, most, err)
	}
}

// Of two imports into one account at once, on two servers, only one gets the
// last room.
func testImportsShareRoom(t *testing.T, s Store) {
	w := newFileWorld(s)
	exports, most := make([][]byte, 2), int64(0)
	for i, who := range []kernel.OwnerID{"o_first", "o_second"} {
		exporter(t, s, who)
		th := openedArtifact(t, s, who, "p_"+string(who))
		most = storedBytes(t, s, who)
		var out bytes.Buffer
		must(t, w.limited(0, &byteBlobs{}).Export(ctx, who, &out))
		exports[i] = out.Bytes()
		must(t, s.Library().RemoveArtifact(ctx, th, t0))
		_, err := s.Library().PurgeArtifact(ctx, who, th.ID, library.ContentFiles{})
		must(t, err)
	}
	w.member(t)
	// Both have found room before either writes.
	var checked, done sync.WaitGroup
	checked.Add(len(exports))
	errs := make([]error, len(exports))
	for i, file := range exports {
		svc := account.NewService(account.Deps{Store: s.Account(), Clock: w.clock, Blobs: &byteBlobs{}, Renderer: plainText{},
			Archive: beforeImport{s.Archive(), func() { checked.Done(); checked.Wait() }},
			Sweeper: files.NewDropper(s.Files(), w.blobs), Config: account.Config{DefaultQuota: account.Quota{MaxBytes: most}}})
		done.Go(func() { errs[i] = importOf(svc, file) })
	}
	done.Wait()
	if errs[0] != nil {
		errs[0], errs[1] = errs[1], errs[0]
	}
	if errs[0] != nil || !kernel.Is(errs[1], kernel.KindForbidden) {
		t.Errorf("two imports with room for one: %v and %v, want one done and one refused", errs[0], errs[1])
	}
	if got := storedBytes(t, s, owner); got == 0 || got > most {
		t.Errorf("the account stores %d bytes, its limit is %d", got, most)
	}
}
