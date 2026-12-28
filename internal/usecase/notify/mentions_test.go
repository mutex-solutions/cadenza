package notify_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestMentionNotices(t *testing.T) {
	w := setupTeam(t, librarydomain.RoleEdit)
	w.phone(t, w.ana, "2")
	w.Person(t, "bao")
	chi, _ := w.Person(t, "chi")
	noErr(t, w.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: w.ana, Person: chi, ArtifactID: "earlier",
		Role: "view", State: "in", CameBy: "handle", AcceptedAt: w.Clock.Now(), CreatedAt: w.Clock.Now()}))
	_, err := w.Library.Show(ctx, w.agent, library.ShowInput{ThreadID: w.plan, Title: "Plan", Summary: "@bao @chi @mai @missing", RetryID: "names",
		Attachments: []library.AttachmentInput{file(t, w.Env, w.agent)}})
	noErr(t, err)
	drain(t, w.Env, w.sub)
	got := w.anasPhone(t, false, func(library.Reach) { noErr(t, w.Sharing.ProcessMentions(ctx)) })
	titles := strings.Join(got, " / ")
	if len(got) != 2 || !strings.Contains(titles, "wants to share something with @bao: Plan") || !strings.Contains(titles, "shared something with @chi: Plan") {
		t.Errorf("owner: %q", titles)
	}
	had := len(w.Push.Messages())
	drain(t, w.Env, w.sub)
	msgs := w.Push.Messages()[had:]
	if len(msgs) != 1 || !strings.Contains(msgs[0].Title, "mentioned you") || msgs[0].URL != "/a/"+w.plan {
		t.Errorf("already in: %+v", msgs)
	}
}
