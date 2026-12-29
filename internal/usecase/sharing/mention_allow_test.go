package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func (f *fixture) askBao(t *testing.T) string {
	t.Helper()
	f.artifact = f.publish(t, "")
	f.mentionPost(t, "@bao")
	if len(f.mentionQuestions(t)) != 1 {
		t.Fatal("expected a fresh question")
	}
	return f.artifact
}

func (f *fixture) answerBao(t *testing.T, allow bool) {
	t.Helper()
	must(t, f.Sharing.DecideMention(ctx, library.Caller{Account: f.ana}, f.artifact, string(f.bao), allow))
}

func TestMentionAllowAcrossArtifacts(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.SetMentionLevel(ctx, f.ana, "edit"))
	f.askBao(t)
	f.answerBao(t, false)
	other := f.askBao(t)
	first := f.askBao(t)
	f.answerBao(t, true)
	f.artifact = other
	if len(f.mentionQuestions(t)) != 0 || len(f.listed(t)) != 0 {
		t.Error("other question not closed without sharing")
	}
	row, err := f.Store.Sharing().GetSharePerson(ctx, first, f.bao)
	must(t, err)
	if row.State != "invited" || row.Role != "view" {
		t.Fatal("first invitation must be to view")
	}
	_, f.agent = f.Session(t, f.Machine(t, "other"), "session-2")
	f.file = f.UploadAs(t, f.agent, "b.png", media.TypePNG, []byte("other pixels"))
	for _, fast := range []bool{true, false} {
		f.artifact = f.publish(t, "")
		post := f.mentionPost(t, "@bao")
		if fast {
			got := f.Sharing.PostMentions(ctx, f.agent, post)
			if len(got) != 1 || got[0].State != "invited" {
				t.Errorf("second agent: %+v", got)
			}
		}
		if len(f.mentionQuestions(t)) != 0 {
			t.Error("asked again before acceptance")
			continue
		}
		row, err = f.Store.Sharing().GetSharePerson(ctx, f.artifact, f.bao)
		must(t, err)
		if row.State != "invited" || row.Role != "edit" {
			t.Fatalf("later invitation: %+v", row)
		}
	}
}

func TestMentionAskAgainAfterRevocation(t *testing.T) {
	for _, action := range []string{"remove", "block", "take back", "no copies", "off"} {
		t.Run(action, func(t *testing.T) {
			f := setup(t)
			f.askBao(t)
			f.answerBao(t, true)
			f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
			// Another acceptance must not override an owner's later withdrawal.
			f.previously(t, f.bao, false)
			switch action {
			case "remove":
				_, err := f.Sharing.SetSharePerson(ctx, library.Caller{Account: f.ana}, f.artifact, string(f.bao), sharing.PersonSet{Removed: true})
				must(t, err)
			case "block":
				must(t, f.Sharing.Block(ctx, f.ana, string(f.bao), true))
				must(t, f.Sharing.Block(ctx, f.ana, string(f.bao), false))
			case "take back":
				f.send(t, "@bao")
				must(t, f.Sharing.TakeBackFrom(ctx, f.ana, string(f.bao)))
			case "no copies":
				must(t, f.Sharing.TakeBackFrom(ctx, f.ana, string(f.bao)))
			case "off":
				must(t, f.Sharing.SetMentionLevel(ctx, f.ana, "off"))
				must(t, f.Sharing.SetMentionLevel(ctx, f.ana, "view"))
			}
			f.askBao(t)
		})
	}
}

func TestMentionPermissionUsesVisibleName(t *testing.T) {
	f := setup(t)
	f.named(t, f.bao, "Bao Le")
	f.askBao(t)
	f.answerBao(t, true)
	check := func(when string) {
		t.Helper()
		settings, err := f.Sharing.MentionSettings(ctx, f.ana)
		must(t, err)
		if len(settings.Allowed) != 1 || settings.Allowed[0].Handle != "bao" || settings.Allowed[0].Name != "Bao Le" {
			t.Errorf("%s: %+v, want the name the owner knew", when, settings.Allowed)
		}
	}
	check("before")
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
	check("blocked")
	f.named(t, f.bao, "Quiet Person")
	must(t, f.choose(f.bao, "quiet.place"))
	check("with another name and handle")
}

func TestMentionAllowSettlesEarlierQueuedWords(t *testing.T) {
	f := setup(t)
	first := f.askBao(t)
	other := f.publish(t, "")
	f.artifact = other
	f.mentionPost(t, "@bao")
	f.artifact = first
	f.answerBao(t, true)
	f.artifact = other
	if len(f.mentionQuestions(t)) != 0 || len(f.listed(t)) != 0 {
		t.Fatal("older queued word asked again or invited")
	}
}

func TestMentionAskAgainAfterTakingOutReader(t *testing.T) {
	p := hereOnly(t)
	p.askBao(t)
	p.answerBao(t, true)
	c := p.link(t, sharing.CopyLinkInput{})
	p.accept(t, p.bao, c.Link)
	must(t, p.svc.TakeOutReader(ctx, p.ana, c.ID, string(p.bao)))
	p.askBao(t)
}

func TestMentionPermissionOutlivesArtifact(t *testing.T) {
	f := setup(t)
	f.askBao(t)
	f.answerBao(t, true)
	must(t, f.Library.Delete(ctx, f.ana, f.artifact))
	f.artifact = f.publish(t, "")
	got := f.Sharing.PostMentions(ctx, f.agent, f.mentionPost(t, "@bao"))
	if len(got) != 1 || got[0].State != "invited" {
		t.Fatalf("deleting the artifact forgot the person: %+v", got)
	}
}
