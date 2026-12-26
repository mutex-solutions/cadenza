package sharing_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestMentionDraftIgnoresNamesTakenBeforeKeep(t *testing.T) {
	f := setup(t)
	rev := int64(0)
	d, err := f.Library.SaveDraft(ctx, f.ana, library.DraftInput{Title: "Note", Body: "@mia", Live: true, Revision: &rev})
	must(t, err)
	f.Person(t, "mia")
	f.Clock.Advance(time.Hour)
	_, err = f.Library.KeepResting(ctx)
	must(t, err)
	must(t, f.Sharing.ProcessMentions(ctx))
	live, err := f.Library.Draft(ctx, f.ana, d.ID)
	must(t, err)
	if live.ArtifactID == "" {
		t.Fatal("not kept")
	}
	rows, err := f.Store.Sharing().ListSharePeople(ctx, f.ana, live.ArtifactID)
	must(t, err)
	if len(rows) > 0 {
		t.Fatalf("Handle claimed after draft save: %d invitations, state %s", len(rows), rows[0].State)
	}
}

func TestMentionIgnoresInlineCodeAndLinks(t *testing.T) {
	f := setup(t)
	posts, err := f.Store.Library().ListPosts(ctx, f.ana, f.artifact)
	must(t, err)
	_, err = f.Library.AddReply(ctx, f.ana, library.ReplyInput{PostID: posts[0].ID, Kind: "note", Text: `Example: <code> @bao </code> and <a href="https://example.org"> @chi </a>`})
	must(t, err)
	must(t, f.Sharing.ProcessMentions(ctx))
	if n := len(f.listed(t)); n != 0 {
		t.Fatalf("inline HTML code and link: %d invitations", n)
	}
}

func TestMentionEditedOutKeepsQuestion(t *testing.T) {
	f := setup(t)
	f.mentionPost(t, "@bao")
	f.mentionPost(t, "gone")
	if len(f.mentionQuestions(t)) != 1 {
		t.Fatal("lost question")
	}
}

func TestMentionUndoCancelsPendingWork(t *testing.T) {
	f := setup(t)
	f.previously(t, f.bao, false)
	f.mentionPost(t, "@bao @chi")
	must(t, f.Library.Delete(ctx, f.ana, f.artifact))
	must(t, f.Library.Restore(ctx, f.ana, f.artifact))
	must(t, f.Sharing.ProcessMentions(ctx))
	if n := len(f.listed(t)); n != 0 {
		t.Errorf("Undo: %d invitations from before Delete", n)
	}
	if qs := f.mentionQuestions(t); len(qs) != 0 {
		t.Error("Undo restored a question from before Delete")
	}
}

func TestMentionReformattingCodeDoesNotShare(t *testing.T) {
	f := setup(t)
	f.previously(t, f.bao, false)
	f.mentionPost(t, "`_@bao_`")
	if len(f.mentionQuestions(t)) != 0 || len(f.listed(t)) != 0 {
		t.Fatal("shared before edit")
	}
	f.mentionPost(t, "_@bao_")
	if n := len(f.mentionQuestions(t)) + len(f.listed(t)); n != 0 {
		t.Fatalf("removing only backticks: %d invitations", len(f.listed(t)))
	}
}

func TestMentionAfterAcceptNotifiesMember(t *testing.T) {
	f := setup(t)
	posts, err := f.Store.Library().ListPosts(ctx, f.ana, f.artifact)
	must(t, err)
	comment := func(text string) {
		_, err := f.Library.AddReply(ctx, f.ana, library.ReplyInput{PostID: posts[0].ID, Kind: "note", Text: text})
		must(t, err)
		must(t, f.Sharing.ProcessMentions(ctx))
	}
	comment("Xin chào @bao")
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	before, err := f.Store.Sharing().ListMentions(ctx, f.ana, f.artifact)
	must(t, err)
	comment("Ngày mai @bao xem lại nhé")
	after, err := f.Store.Sharing().ListMentions(ctx, f.ana, f.artifact)
	must(t, err)
	if len(before) != 1 || len(after) != 1 || before[0] != after[0] {
		t.Error("member notice changed the original invitation")
	}
	wants(t, "member", f.listed(t), []string{"@bao view in"})
	events, err := f.Store.Events().ListEvents(ctx, f.bao, 0, 100)
	must(t, err)
	count := 0
	for _, e := range events {
		if e.Kind == sharingdomain.EventSharedChanged && e.RefID == library.MentionRef {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("want one mention notice after acceptance, got %d", count)
	}
}

func TestMentionRealPersonAfterUnmatchedWords(t *testing.T) {
	f := setup(t)
	var text strings.Builder
	for i := range 64 {
		fmt.Fprintf(&text, "@nobody%d ", i)
	}
	text.WriteString("Mời @bao")
	f.mentionPost(t, text.String())
	must(t, f.Sharing.ProcessMentions(ctx)) // first batch
	if got := len(f.mentionQuestions(t)); got != 1 {
		t.Fatalf("want one question for the only real person, got %d", got)
	}
}

func TestMentionOffAtSaveOrMatchAsks(t *testing.T) {
	for _, levels := range [][2]string{{"off", "edit"}, {"edit", "off"}} {
		t.Run(levels[0]+" to "+levels[1], func(t *testing.T) {
			f := setup(t)
			f.previously(t, f.bao, false)
			must(t, f.Sharing.SetMentionLevel(ctx, f.ana, levels[0]))
			f.mentionPost(t, "@bao")
			must(t, f.Sharing.SetMentionLevel(ctx, f.ana, levels[1]))
			if qs := f.mentionQuestions(t); len(qs) != 1 || len(f.listed(t)) != 0 {
				t.Fatalf("Off: %d questions, %d invitations", len(qs), len(f.listed(t)))
			}
		})
	}
}

func TestMentionOnlyKnowsEarlierAcceptancesInTheSameMillisecond(t *testing.T) {
	for _, kind := range []string{"copy", "original"} {
		t.Run(kind, func(t *testing.T) {
			f := setup(t)
			if kind == "copy" {
				f.send(t, "@bao")
			}
			f.mentionPost(t, "@bao")
			if kind == "copy" {
				_, err := f.Sharing.Decide(ctx, f.bao, f.shared(t, f.bao)[0].ID, sharingdomain.ShareAcceptOnce)
				must(t, err)
			} else {
				f.previously(t, f.bao, false)
			}
			if qs := f.mentionQuestions(t); len(qs) != 1 || len(f.listed(t)) != 0 {
				t.Fatalf("Accepted after save: %d questions, %d invitations", len(qs), len(f.listed(t)))
			}
		})
	}
}

func TestMentionUndoDoesNotReopenQuestion(t *testing.T) {
	f := setup(t)
	f.mentionPost(t, "@bao")
	if len(f.mentionQuestions(t)) != 1 {
		t.Fatal("missing question before delete")
	}
	must(t, f.Library.Delete(ctx, f.ana, f.artifact))
	must(t, f.Library.Restore(ctx, f.ana, f.artifact))
	if len(f.mentionQuestions(t)) != 0 {
		t.Fatal("Undo brought back a pending decision")
	}
}

func TestMentionDraftNeedsLiveSenderAtSave(t *testing.T) {
	f := setup(t)
	must(t, f.Store.Sharing().SaveProfile(ctx, sharingdomain.DefaultProfile(f.ana)))
	rev := int64(0)
	d, err := f.Library.SaveDraft(ctx, f.ana, library.DraftInput{Title: "Note", Body: "@bao", Live: true, Revision: &rev})
	must(t, err)
	f.Handle(t, f.ana, "ana")
	f.Clock.Advance(time.Hour)
	_, err = f.Library.KeepResting(ctx)
	must(t, err)
	must(t, f.Sharing.ProcessMentions(ctx))
	live, err := f.Library.Draft(ctx, f.ana, d.ID)
	must(t, err)
	rows, err := f.Store.Sharing().ListSharePeople(ctx, f.ana, live.ArtifactID)
	must(t, err)
	if len(rows) != 0 {
		t.Fatal("later sender name shared an earlier draft")
	}
}

func TestMentionUndoDoesNotShareAnUnkeptDraft(t *testing.T) {
	f := setup(t)
	rev := int64(0)
	d, err := f.Library.SaveDraft(ctx, f.ana, library.DraftInput{Title: "Note", Body: "Initial", Live: true, Revision: &rev})
	must(t, err)
	out, err := f.Library.PublishDraft(ctx, f.ana, library.PublishDraftInput{ID: d.ID, Revision: d.Revision, Keep: true})
	must(t, err)
	_, err = f.Library.SaveDraft(ctx, f.ana, library.DraftInput{ID: d.ID, Title: "Note", Body: "@bao", Live: true, Revision: &d.Revision, BaseVersion: out.Version})
	must(t, err)
	must(t, f.Library.Delete(ctx, f.ana, out.ArtifactID))
	must(t, f.Library.Restore(ctx, f.ana, out.ArtifactID))
	must(t, f.Library.KeepNote(ctx, f.ana, out.ArtifactID))
	must(t, f.Sharing.ProcessMentions(ctx))
	rows, err := f.Store.Sharing().ListSharePeople(ctx, f.ana, out.ArtifactID)
	must(t, err)
	if len(rows) != 0 {
		t.Fatal("Undo shared a draft saved before Delete")
	}
}
