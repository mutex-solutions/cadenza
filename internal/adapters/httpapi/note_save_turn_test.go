package httpapi_test

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// waits is a store where before happens while a change waits for its turn: the
// change is prepared, and its transaction has not begun.
type waits struct {
	library.Store
	before func()
}

func (s waits) InTx(ctx context.Context, fn func(library.Repo) error) error {
	s.before()
	return s.Store.InTx(ctx, fn)
}

// over is the library over another store.
func (w *together) over(s library.Store) *library.Service {
	return w.overWithFiles(s, w.Files)
}

func (w *together) overWithFiles(s library.Store, f library.Files) *library.Service {
	return library.NewService(library.Deps{Store: s, Files: f, Templates: w.Catalog, Renderer: testkit.Markdown{},
		Clock: w.Clock, Publisher: w.Bus, Permissions: w.Permission, Sessions: w.Access, BaseURL: w.BaseURL})
}

func (w *together) editor(t *testing.T, id string) library.Reach {
	t.Helper()
	w.place(t, w.ana, id, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	x, err := w.Library.Resolve(t.Context(), library.Caller{Account: w.mai}, id, librarydomain.RoleEdit)
	w.must(t, err)
	return x
}

// What Mai does is news to Ana also when Ana looked at the artifact while it
// waited for its turn: she has not seen it.
func TestWhatWaitedWhileTheOwnerLookedIsNews(t *testing.T) {
	for name, do := range map[string]func(context.Context, *library.Service, library.Reach, work) error{
		"a save": func(ctx context.Context, l *library.Service, x library.Reach, _ work) error {
			_, err := l.SaveNote(ctx, x, library.NoteSave{BaseVersion: 1, Body: "unseen"})
			return err
		},
		"a put back": func(ctx context.Context, l *library.Service, x library.Reach, _ work) error {
			_, err := l.PutBackAs(ctx, x, library.PutBackInput{Version: 1, BaseVersion: 2})
			return err
		},
		"a comment": func(ctx context.Context, l *library.Service, x library.Reach, on work) error {
			_, err := l.AddReplyAs(ctx, x, library.ReplyInput{PostID: on.post, Kind: librarydomain.ReplyNote, Text: "hm"})
			return err
		},
		"an answer": func(ctx context.Context, l *library.Service, x library.Reach, on work) error {
			_, err := l.AnswerAs(ctx, x, on.question, library.AnswerInput{Text: "yes"})
			return err
		},
		"answers sent together": func(ctx context.Context, l *library.Service, x library.Reach, on work) error {
			_, err := l.SendAnswersAs(ctx, x, library.SendAnswersInput{SendID: "send-0001", Answers: []library.QueuedAnswer{{QuestionID: on.question, Text: "yes"}}})
			return err
		},
		"a comment taken back": func(ctx context.Context, l *library.Service, x library.Reach, on work) error {
			return l.TakeBackAs(ctx, x, on.ownReply)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newTogetherAt(t)
			on := w.work(t, false)
			if name == "a save" {
				on.page, _ = w.sharedNote(t, w.anaToken, "Trip")
			}
			x := w.editor(t, on.page)
			if name == "a comment taken back" {
				mais, err := w.Library.AddReplyAs(t.Context(), x, library.ReplyInput{PostID: on.post, Kind: librarydomain.ReplyNote, Text: "hm"})
				w.must(t, err)
				on.ownReply = mais.ReplyID
			}
			lib := w.over(waits{w.Store.Library(), func() {
				w.Clock.Advance(time.Second)
				w.must(t, w.Library.MarkRead(t.Context(), w.ana, on.page))
				w.Clock.Advance(time.Second)
			}})
			w.must(t, do(t.Context(), lib, x, on))
			th, err := w.Store.Library().GetThread(t.Context(), w.ana, on.page)
			w.must(t, err)
			if !th.Unread() {
				t.Errorf("it is from %s, and ana looked at %s", th.UpdatedAt, th.ReadAt)
			}
		})
	}
}

// A save that waits over midnight counts whole in the new day, its picture too.
func TestASaveOverMidnightCountsInTheNewDay(t *testing.T) {
	w := newTogetherAt(t)
	note, _ := w.sharedNote(t, w.anaToken, "Trip")
	x := w.editor(t, note)
	in := library.NoteSave{BaseVersion: 1, Body: "x", Files: []media.FileRef{w.picture(t, w.maiToken, "0123456789")}}
	now := w.Clock.Now().UTC()
	w.Clock.Advance(now.Truncate(24 * time.Hour).Add(24*time.Hour - time.Second).Sub(now))
	_, err := w.over(waits{w.Store.Library(), func() { w.Clock.Advance(time.Second) }}).SaveNote(t.Context(), x, in)
	w.must(t, err)
	if day, minute := w.usage(t, x); day != (library.MemberUse{Bytes: 11, Versions: 1}) || minute != day {
		t.Errorf("counted %+v in the day and %+v in the minute", day, minute)
	}
}

// One picture saved in two of Ana's notes at the same moment takes her room
// once, and counts once.
func TestAPictureInTwoNotesAtOnceCountsOnce(t *testing.T) {
	w := newTogetherAt(t)
	a, _ := w.sharedNote(t, w.anaToken, "A")
	b, _ := w.sharedNote(t, w.anaToken, "B")
	x, y := w.editor(t, a), w.editor(t, b)
	in := library.NoteSave{BaseVersion: 1, Body: "x", Files: []media.FileRef{w.picture(t, w.maiToken, "0123456789")}}
	// Use independent file locks over the same records. ConfirmFor holds a
	// picture's lock through commit, so a nested save through the same service
	// would wait for itself instead of testing the store's count.
	other := files.NewService(w.Store.Files(), w.Blobs, w.Clock)
	w.must(t, w.Files.Confirm(t.Context(), w.mai, in.Files))
	_, err := w.overWithFiles(waits{w.Store.Library(), func() {
		_, err := w.Library.SaveNote(t.Context(), y, in)
		w.must(t, err)
	}}, other).SaveNote(t.Context(), x, in)
	w.must(t, err)
	if day, _ := w.usage(t, x); day != (library.MemberUse{Bytes: 12, Versions: 2}) {
		t.Errorf("counted %+v, want two texts and the picture once", day)
	}
}

// reads counts the versions read whole.
type reads struct {
	library.Store
	posts int
}

type readsIn struct {
	library.Repo
	n *reads
}

func (s *reads) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return s.Store.InTx(ctx, func(r library.Repo) error { return fn(readsIn{r, s}) })
}

func (s *reads) ListPosts(ctx context.Context, owner kernel.OwnerID, id string) ([]library.Post, error) {
	posts, err := s.Store.ListPosts(ctx, owner, id)
	s.posts += len(posts)
	return posts, err
}

func (r readsIn) ListPosts(ctx context.Context, owner kernel.OwnerID, id string) ([]library.Post, error) {
	posts, err := r.Repo.ListPosts(ctx, owner, id)
	r.n.posts += len(posts)
	return posts, err
}

// A note saves itself all the time, so a save does not read every version
// there is: not without pictures, and not with those of the latest version.
func TestASaveDoesNotReadTheWholeHistory(t *testing.T) {
	w, note, _ := newSharedNote(t)
	x := w.editor(t, note)
	pictures := w.text(t, note, w.maiToken).Files
	if len(pictures) == 0 {
		t.Fatal("the note has no picture")
	}
	s := &reads{Store: w.Store.Library()}
	for i, files := range [][]media.FileRef{pictures, nil} {
		if _, err := w.over(s).SaveNote(t.Context(), x, library.NoteSave{BaseVersion: i + 1, Body: "text", Files: files}); err != nil {
			t.Fatal(err)
		}
		if s.posts != 0 {
			t.Errorf("with %d pictures it reads %d versions", len(files), s.posts)
		}
	}
}
