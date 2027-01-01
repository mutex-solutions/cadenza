package storetest

// Which files count: those that an artifact, a version, a draft, a held copy or
// a template still needs. The page, the list for admins and the refusal of a
// new file say the same number, and nothing is deleted for it.

import (
	"bytes"
	"crypto/ed25519"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func neededFileTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"NeededDraftThrownAway":   testNeededDraftThrownAway,
		"NeededPictureTakenOut":   testNeededPictureTakenOut,
		"NeededByVersions":        testNeededByVersions,
		"NeededByCopiesTemplates": testNeededByCopiesTemplates,
		"NeededByTwoAccounts":     testNeededByTwoAccounts,
		"NeededNotByWordsAlone":   testNeededNotByWordsAlone,
		"NeededTogether":          testNeededTogether,
		"NeededOnlyLookedAt":      testNeededOnlyLookedAt,
		"NeededNotAnExport":       testNeededNotAnExport,
		"KeptFilesHaveALimit":     testKeptFilesHaveALimit,
	}
}

// roomWorld is a world whose accounts store at most a number of bytes.
type roomWorld struct {
	*fileWorld
	acc *account.Service
}

func newRoomWorld(s Store, most int64) *roomWorld {
	w := newFileWorld(s)
	return &roomWorld{w, w.held(most, w.files)}
}

// held holds f to a storage limit of most bytes.
func (w *fileWorld) held(most int64, f *files.Service) *account.Service {
	acc := w.limited(most, &byteBlobs{})
	f.UseQuota(acc)
	return acc
}

// sized is uploaded for a picture of size bytes; the error is the upload's.
func (w *roomWorld) sized(name string, size int64) (media.FileRef, error) {
	ref := picture(name)
	ref.Size = size
	_, err := w.files.PrepareUpload(ctx, owner, []media.FileRef{ref})
	if err == nil {
		w.blobs.put(ref)
	}
	return ref, err
}

// draft saves a new draft with the pictures.
func (w *roomWorld) draft(refs ...media.FileRef) (string, error) {
	d, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Trip", Body: "x", Files: refs})
	return d.ID, err
}

// wantUsed fails unless the page and the list for admins show n bytes for who.
func wantUsed(t *testing.T, acc *account.Service, who kernel.OwnerID, when string, n int64) {
	t.Helper()
	u, err := acc.Usage(ctx, who)
	must(t, err)
	all, err := acc.Accounts(ctx)
	must(t, err)
	for _, a := range all.Accounts {
		if a.ID == string(who) && (u.Bytes != n || a.Usage.Bytes != n) {
			t.Errorf("%s: the page shows %d bytes and admins see %d, want %d", when, u.Bytes, a.Usage.Bytes, n)
		}
	}
}

func wantRefusedWith(t *testing.T, when string, err error, words string) {
	t.Helper()
	if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), words) {
		t.Errorf("%s: %v, want a refusal with %q", when, err, words)
	}
}

const kb = 1 << 10

// A draft with a picture of 600 KB is thrown away under a limit of 1,000 KB.
func testNeededDraftThrownAway(t *testing.T, s Store) {
	w := newRoomWorld(s, 1000*kb)
	first, err := w.sized("first", 600*kb)
	must(t, err)
	id, err := w.draft(first)
	must(t, err)
	wantUsed(t, w.acc, owner, "in a draft", 600*kb)
	must(t, discarded(w.lib.DiscardDraft(ctx, owner, id, 0)))
	wantUsed(t, w.acc, owner, "thrown away", 0)
	w.wantKept(t, first)
	wantUsed(t, w.limited(1000*kb, &byteBlobs{}), owner, "after a restart", 0)

	second, err := w.sized("second", 600*kb)
	must(t, err)
	_, err = w.draft(second)
	must(t, err)
	// Undo: what the person already has comes back, also over the limit.
	id, err = w.draft(first)
	must(t, err)
	wantUsed(t, w.acc, owner, "brought back", 1200*kb)
	_, err = w.sized("third", 1)
	wantRefusedWith(t, "a new picture over the limit", err, "this would exceed the storage limit: 1200 of 1000 KB used")
	must(t, discarded(w.lib.DiscardDraft(ctx, owner, id, 0)))
	wantUsed(t, w.acc, owner, "thrown away again", 600*kb)
	_, err = w.sized("third", 1)
	must(t, err)
}

func testNeededPictureTakenOut(t *testing.T, s Store) {
	w := newRoomWorld(s, 1000)
	a, err := w.sized("a", 300)
	must(t, err)
	b, err := w.sized("b", 200)
	must(t, err)
	id, err := w.draft(a, b)
	must(t, err)
	save := func(refs ...media.FileRef) {
		t.Helper()
		_, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{ID: id, Title: "Trip", Body: "x", Files: refs})
		must(t, err)
	}
	wantUsed(t, w.acc, owner, "both", 500)
	save(a)
	wantUsed(t, w.acc, owner, "one taken out", 300)
	save(b, a)
	wantUsed(t, w.acc, owner, "put back", 500)
	save()
	wantUsed(t, w.acc, owner, "both taken out", 0)
	w.wantKept(t, a, b)
}

// A file counts while any version has it, and for as long as its deleted
// artifact or draft can be brought back.
func testNeededByVersions(t *testing.T, s Store) {
	w := newRoomWorld(s, 0)
	old, latest, drafted := w.stored(t, "old"), w.stored(t, "latest"), w.stored(t, "drafted")
	id, draft := w.canvas(t, old, latest)
	_, err := w.lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: draft})
	must(t, err)
	wantUsed(t, w.acc, owner, "in two versions", 18)
	_, err = w.lib.SaveDraft(ctx, owner, library.DraftInput{ArtifactID: id, BaseVersion: 2, Title: "Notes", Body: "v3", Files: []media.FileRef{drafted}})
	must(t, err)
	wantUsed(t, w.acc, owner, "and in a draft of it", 27)
	must(t, w.lib.Delete(ctx, owner, id))
	wantUsed(t, w.acc, owner, "deleted", 27)
	must(t, w.lib.Restore(ctx, owner, id))
	wantUsed(t, w.acc, owner, "brought back", 27)
	must(t, w.lib.Delete(ctx, owner, id))
	w.clock.Advance(library.DeleteGrace + time.Minute)
	w.sweep(t, 1)
	wantUsed(t, w.acc, owner, "gone for good", 0)
	w.wantGone(t, old, latest, drafted)
}

func testNeededByCopiesTemplates(t *testing.T, s Store) {
	w := newRoomWorld(s, 0)
	held := w.stored(t, "held")
	wantUsed(t, w.acc, owner, "nothing uses it", 0)
	c := w.received(t, held)
	wantUsed(t, w.acc, owner, "in a copy", 9)
	w.remove(t, c)
	wantUsed(t, w.acc, owner, "in a removed copy", 9)
	w.clock.Advance(library.DeleteGrace + time.Minute)
	w.sweepCopies(t, 1)
	wantUsed(t, w.acc, owner, "in an emptied copy", 0)

	shown := w.stored(t, "shown")
	must(t, s.Catalog().Change(ctx, owner, func(c catalogdomain.Writer) error {
		return c.CreateBlock(ctx, &catalogdomain.Stored{Owner: owner, Name: "card", Version: 1, Source: "owner", CreatedAt: t0,
			Definition: []byte(`{"name":"card","sample":{"photo":{"sha256":"` + shown.SHA256 + `"}}}`)})
	}))
	wantUsed(t, w.acc, owner, "in a block", 9)
}

func testNeededByTwoAccounts(t *testing.T, s Store) {
	w := newRoomWorld(s, 0)
	both := w.stored(t, "both")
	haveAccount(s, uploader)
	must(t, s.Files().SaveFile(ctx, &files.Record{Owner: uploader, SHA256: both.SHA256, Size: 9, Type: both.Type, Name: "b", CreatedAt: t0}))
	id, err := w.draft(both)
	must(t, err)
	wantUsed(t, w.acc, owner, "in the draft", 9)
	wantUsed(t, w.acc, uploader, "in somebody else's draft", 0)
	must(t, discarded(w.lib.DiscardDraft(ctx, owner, id, 0)))
	_, err = w.lib.SaveDraft(ctx, uploader, library.DraftInput{Title: "Mine", Body: "x", Files: []media.FileRef{both}})
	must(t, err)
	wantUsed(t, w.acc, owner, "thrown away", 0)
	wantUsed(t, w.acc, uploader, "in their own draft", 9)
}

// A draft shows the files on its list. Words in its text that only name one
// show nothing, and keep nothing when it is purged.
func testNeededNotByWordsAlone(t *testing.T, s Store) {
	w := newRoomWorld(s, 0)
	listed, named := w.stored(t, "listed"), w.stored(t, "named")
	_, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Trip", Files: []media.FileRef{listed},
		Body: "![a](cadenza-file:" + listed.SHA256 + ") ![b](cadenza-file:" + named.SHA256 + ")"})
	must(t, err)
	wantUsed(t, w.acc, owner, "one on the list, both in the text", 9)
	w.wantKept(t, listed, named)
}

// The files of one save are held to the limit together, though none of them is
// used before the save is stored. A refused save changes nothing that counts.
func testNeededTogether(t *testing.T, s Store) {
	w := newRoomWorld(s, 1000)
	var refs []media.FileRef
	for _, name := range []string{"a", "b", "c"} {
		ref, err := w.sized(name, 400)
		must(t, err)
		refs = append(refs, ref)
	}
	_, err := w.draft(refs...)
	wantRefusedWith(t, "three together", err, "this would exceed the storage limit")
	wantUsed(t, w.acc, owner, "refused", 0)
	_, err = w.draft(refs[:2]...)
	must(t, err)
	wantUsed(t, w.acc, owner, "two together", 800)
}

func (w *keptWorld) roomShare(t *testing.T, acc *account.Service) *fileshare.Service {
	return fileshare.NewService(fileshare.Deps{Library: w.lib, Files: w.files, Blobs: w.blobs, Settings: w.s.Settings(), Clock: w.clock,
		Quota: acc, Key: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, 32)), TempDir: t.TempDir()})
}

// A .cadenza file that is looked at, damaged or refused stays stored and counts
// for nothing. Opened, what is inside it counts, once.
func testNeededOnlyLookedAt(t *testing.T, s Store) {
	inBothStorages(t, s, strings.Repeat("a plan to look at ", 200), func(t *testing.T, w *keptWorld) {
		size := int64(len(w.data))
		before := usageNow(t, s)
		most := before.Bytes + before.KeptBytes + 3*size
		acc := w.held(most, w.files)
		open := func(file []byte, accept bool) (fileshare.OpenFileOutput, error) {
			t.Helper()
			ref := w.refOf("in.cadenza", file)
			w.upload(t, owner, ref, file)
			out, err := w.roomShare(t, acc).Open(ctx, owner, fileshare.OpenFileInput{File: ref, Accept: accept})
			if !w.recorded(t, ref) {
				t.Error("the .cadenza file is not on record")
			}
			return out, err
		}
		file := w.parcelBy(t, w.ref.SHA256[0]) // a sender nobody accepted yet
		_, err := open(file, false)
		must(t, err)
		wantUsed(t, acc, owner, "looked at", before.Bytes)
		if _, err := open(append([]byte("no zip"), w.data...), true); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("a broken file: %v", err)
		}
		wantUsed(t, acc, owner, "broken", before.Bytes)

		full := w.held(before.Bytes+size-1, w.files)
		_, err = w.roomShare(t, full).Open(ctx, owner, fileshare.OpenFileInput{File: w.refOf("in.cadenza", file), Accept: true})
		wantRefusedWith(t, "opened without room", err, "this would exceed the storage limit")
		wantUsed(t, full, owner, "refused", before.Bytes)
		w.held(most, w.files)
		_, err = open(file, true)
		must(t, err)
		u, err := acc.Usage(ctx, owner)
		must(t, err)
		if got := u.Bytes - before.Bytes; got < size || got >= size+int64(len(file)) {
			t.Errorf("opened it takes %d bytes, want the %d inside it and its text", got, size)
		}
	})
}

// An export is on record for its link only. A full account can still export.
func testNeededNotAnExport(t *testing.T, s Store) {
	inBothStorages(t, s, strings.Repeat("a plan to export ", 200), func(t *testing.T, w *keptWorld) {
		w.upload(t, owner, w.ref, w.data)
		id, _ := w.artifact(t, w.ref)
		u, err := w.limited(0, &byteBlobs{}).Usage(ctx, owner)
		must(t, err)
		acc := w.held(u.Bytes, w.files)
		_, err = w.roomShare(t, acc).Export(ctx, owner, id, fileshare.ExportFileInput{SenderName: "Alex"})
		must(t, err)
		wantUsed(t, acc, owner, "exported", u.Bytes)
	})
}

// Files nothing uses have a limit of their own, as large as the storage limit.
func testKeptFilesHaveALimit(t *testing.T, s Store) {
	w := newRoomWorld(s, 1000)
	var refs []media.FileRef
	for _, name := range []string{"a", "b"} {
		ref, err := w.sized(name, 600)
		must(t, err)
		id, err := w.draft(ref)
		must(t, err)
		must(t, discarded(w.lib.DiscardDraft(ctx, owner, id, 0)))
		refs = append(refs, ref)
	}
	wantUsed(t, w.acc, owner, "both thrown away", 0)
	_, err := w.sized("c", 1)
	wantRefusedWith(t, "a third one", err, "files that aren't in use have reached their own limit: 1200 of 1000 bytes used")
	if u, err := w.acc.Usage(ctx, owner); err != nil || u.Bytes != 0 {
		t.Errorf("after the refusal %+v, %v", u, err)
	}
	w.wantKept(t, refs...)
	_, err = w.draft(refs[0]) // what is stored can still be used, and makes room
	must(t, err)
	c, err := w.sized("c", 300)
	must(t, err)
	_, err = w.draft(c)
	must(t, err)
	wantUsed(t, w.acc, owner, "one in use again", 900)
}
