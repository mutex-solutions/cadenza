package library

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

type mentionLog struct {
	writer   kernel.OwnerID
	waiting  int
	previous *Post
	saved    []Mention
}

func (l *mentionLog) MentionPreviousPost(context.Context, *Post) (*Post, error) {
	return l.previous, nil
}
func (l *mentionLog) MentionsWaiting(_ context.Context, writer kernel.OwnerID) (int, error) {
	l.writer = writer
	return l.waiting, nil
}
func (l *mentionLog) QueueMention(_ context.Context, m Mention) error {
	l.saved = append(l.saved, m)
	return nil
}

func TestOnlyNewMentionsByTheirAuthor(t *testing.T) {
	for _, tc := range []struct {
		name    string
		by      TraceActor
		restore int
		want    int
	}{
		{"guest agent", librarydomain.ByAgent("session", "guest"), 0, 0},
		{"guest", ByPerson("guest"), 0, 1},
		{"owner", ByPerson("owner"), 0, 1},
		{"owners agent", librarydomain.ByAgent("session", "owner"), 0, 1},
		{"put back", ByPerson("owner"), 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log := &mentionLog{previous: &Post{Summary: "@mai @khoa `@code`", Author: "guest"}}
			p := &Post{Owner: "owner", ThreadID: "artifact", ID: "post", Seq: 2, Summary: "typo fixed @khoa @mai @code @bao @bao", RestoredFrom: tc.restore}
			if err := postMentions(t.Context(), log, p, tc.by); err != nil {
				t.Fatal(err)
			}
			if len(log.saved) != tc.want || tc.want == 1 && (log.saved[0].Handle != "bao" || log.saved[0].By != tc.by) {
				t.Fatalf("queued %+v", log.saved)
			}
		})
	}
}

// The names of one owner that wait to be looked up have a limit. Those past it
// are not queued, and the text is saved all the same.
func TestNamesPastTheLimitAreNotQueued(t *testing.T) {
	for waiting, want := range map[int]int{0: 3, MaxMentionsWaiting - 2: 2, MaxMentionsWaiting: 0, MaxMentionsWaiting + 7: 0} {
		log := &mentionLog{waiting: waiting}
		p := &Post{Owner: "owner", ThreadID: "artifact", ID: "post", Seq: 1, Summary: "@mai @bao @khoa"}
		if err := postMentions(t.Context(), log, p, ByPerson("owner")); err != nil || len(log.saved) != want {
			t.Errorf("%d waiting: %d queued, want %d (%v)", waiting, len(log.saved), want, err)
		}
	}
}

func TestMentionsInTextAndTableOnly(t *testing.T) {
	log := &mentionLog{}
	view := json.RawMessage(`{"slots":[{"block":"text","value":{"md":"@mai", "html":"@html"}}, {"block":"code","value":"@code"}, {"block":"table","label":"@label","value":{"rows":[["@bao","@mai"]]}}]}`)
	p := &Post{Owner: "owner", ThreadID: "artifact", ID: "post", Seq: 1, Attachments: []Attachment{{View: view}}}
	if err := postMentions(t.Context(), log, p, ByPerson("owner")); err != nil {
		t.Fatal(err)
	}
	if len(log.saved) != 2 || log.saved[0].Handle != "mai" || log.saved[1].Handle != "bao" {
		t.Fatalf("queued %+v", log.saved)
	}
}

func TestOneSaveLooksUpABoundedNumberOfNames(t *testing.T) {
	names := func(n int) string {
		var text strings.Builder
		for i := range n {
			fmt.Fprintf(&text, "@person%d ", i)
		}
		return text.String()
	}
	for _, tc := range []struct{ inText, want int }{{200, 200}, {17000, 200}} {
		log := &mentionLog{}
		if err := postMentions(t.Context(), log, &Post{Owner: "owner", ThreadID: "artifact", ID: "post", Seq: 1, Summary: names(tc.inText)}, ByPerson("owner")); err != nil {
			t.Fatal(err)
		}
		if len(log.saved) != tc.want || log.saved[0].Handle != "person0" || log.saved[tc.want-1].Handle != "person199" {
			t.Errorf("a post with %d names queued %d", tc.inText, len(log.saved))
		}
		log = &mentionLog{}
		reply := &Reply{Owner: "owner", ThreadID: "artifact", ID: "reply", Text: names(tc.inText)}
		if err := replyMentions(t.Context(), log, ByPerson("owner"), reply, nil); err != nil {
			t.Fatal(err)
		}
		if len(log.saved) != tc.want || len(reply.mentions) != tc.want {
			t.Errorf("a reply with %d names queued %d", tc.inText, len(log.saved))
		}
	}
}

func TestNamesWaitForTheWriterNotTheArtifactOwner(t *testing.T) {
	log := &mentionLog{}
	if err := queueWords(t.Context(), log, Mention{Owner: "owner", By: ByPerson("guest")}, []string{"@bao"}, nil); err != nil || log.writer != "guest" {
		t.Fatalf("writer %q: %v", log.writer, err)
	}
}

// Whoever writes "[@thu][ref]" without an address for it sees only plain
// words, so the save asks for nobody: in a post, a note, a comment, an answer
// and an agent's text. Neither does the address coming or going later.
func TestAReferenceWithoutItsAddressNamesNobody(t *testing.T) {
	const alone, address = "Ask [@thu][ref] and [@chi][]", "\n\n[ref]: https://a.example\n[@chi]: https://b.example"
	for _, tc := range []struct{ name, before, now, want string }{
		{"new", "", alone, ""},
		{"with its address", "", alone + address, ""},
		{"the address goes", alone + address, alone, ""},
		{"the address comes", alone, alone + address, ""},
		{"beside a name", alone, alone + " and @bao", "bao"},
		{"the brackets go", alone, "Ask @thu and @chi", ""},
		{"a name gets brackets", "Ask @thu", "Ask [@thu][ref]", ""},
	} {
		check := func(where string, saved []Mention, err error) {
			t.Helper()
			var got []string
			for _, m := range saved {
				got = append(got, m.Handle)
			}
			if err != nil || strings.Join(got, " ") != tc.want {
				t.Errorf("%s, %s: queued %q, want %q (%v)", tc.name, where, got, tc.want, err)
			}
		}
		by := map[string]TraceActor{"post": ByPerson("owner"), "agent's post": librarydomain.ByAgent("session", "owner")}
		for where, by := range by {
			log := &mentionLog{previous: &Post{Summary: tc.before}}
			err := postMentions(t.Context(), log, &Post{Owner: "owner", ThreadID: "artifact", ID: "post", Seq: 2, Summary: tc.now}, by)
			check(where, log.saved, err)
		}
		log := &mentionLog{}
		reply := &Reply{Owner: "owner", ThreadID: "artifact", ID: "reply", Text: tc.now}
		err := replyMentions(t.Context(), log, ByPerson("owner"), reply, &Reply{Text: tc.before})
		check("comment", log.saved, err)
		log = &mentionLog{}
		reply = &Reply{Owner: "owner", ThreadID: "artifact", ID: "reply", Text: "yes", Note: tc.now}
		err = replyMentions(t.Context(), log, ByPerson("owner"), reply, &Reply{Text: "yes", Note: tc.before})
		check("answer", log.saved, err)
		log = &mentionLog{}
		err = agentMentions(t.Context(), log, &Reply{Owner: "owner", ThreadID: "artifact", ID: "reply", AgentReply: tc.before}, Actor{Owner: "owner", SessionID: "session"}, replyText{text: tc.now})
		check("agent's answer", log.saved, err)
	}
}
