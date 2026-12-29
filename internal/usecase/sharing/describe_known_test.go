package sharing_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A notification can be written after its event, when the person it is about
// has blocked its reader and taken another handle: it says the one they knew.
func TestANotificationNamesAPersonByTheHandleItsReaderKnows(t *testing.T) {
	f := setup(t)
	f.nameless(t, f.bao)
	must(t, f.Sharing.Always(ctx, f.ana, string(f.bao), true))
	_, err := f.Sharing.Send(ctx, f.bao, f.work(t, f.bao), sharing.SendInput{To: "@ana"})
	must(t, err)
	x := f.edits(t, f.bao, "bao")
	comment, err := f.Library.AddReplyAs(ctx, x, library.ReplyInput{PostID: f.latest(t), Kind: librarydomain.ReplyNote, Text: "good"})
	must(t, err)
	must(t, f.Store.Library().CreateReply(ctx, &library.Reply{ID: "r_agent", Owner: f.ana, ThreadID: f.artifact, PostID: f.latest(t), Author: f.bao,
		AuthorAgent: "codex", Kind: librarydomain.ReplyNote, Text: "done", CreatedAt: f.Clock.Now()}))
	about := map[string]eventlogdomain.Event{
		"a copy":             {Kind: eventlogdomain.EventCopyShared, RefID: f.shared(t, f.ana)[0].ID},
		"a comment":          {Kind: eventlogdomain.EventReplyAdded, ThreadID: f.artifact, RefID: comment.ReplyID},
		"an agent's comment": {Kind: eventlogdomain.EventReplyAdded, ThreadID: f.artifact, RefID: "r_agent"},
	}
	d := usecase.Describer(f.Library, f.Sharing)
	check := func(when, want string) {
		t.Helper()
		for name, e := range about {
			e.Owner = f.ana
			info, err := d.Describe(ctx, e)
			must(t, err)
			if !strings.HasSuffix(info.Agent.Name, want) || !strings.HasSuffix(info.Agent.Known, want) {
				t.Errorf("%s, %s: %+v, want %s", when, name, info.Agent, want)
			}
		}
	}
	check("before", "@bao")
	f.movesAway(t, f.ana)
	check("after the new handle", "@bao")
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), false))
	check("once unblocked", "@quiet.place")
}

func TestAPushSentLateNamesTheHandleItsReaderKnows(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.Always(ctx, f.ana, string(f.bao), true))
	_, err := f.Notify.Register(ctx, f.ana, "", notify.DeviceInput{Provider: "webpush", Token: json.RawMessage(`{"endpoint":"https://push.test/1"}`)})
	must(t, err)
	sub := f.Bus.SubscribeTo(f.ana, 100)
	defer sub.Close()
	_, err = f.Sharing.Send(ctx, f.bao, f.work(t, f.bao), sharing.SendInput{To: "@ana"})
	must(t, err)
	f.movesAway(t, f.ana)
	for len(sub.C) > 0 {
		must(t, f.Notify.Handle(ctx, <-sub.C))
	}
	sent := f.Push.Messages()
	if len(sent) != 1 || !strings.Contains(sent[0].Title, "@bao ") {
		t.Fatalf("the phone got %+v", sent)
	}
}
