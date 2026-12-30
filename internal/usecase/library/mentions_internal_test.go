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
