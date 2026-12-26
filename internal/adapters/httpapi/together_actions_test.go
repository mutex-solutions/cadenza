package httpapi_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestTheTraceNamesWhoApprovedThePlan(t *testing.T) {
	w := newTogether(t)
	x := w.edits(t, w.work(t, true))
	var reply spec.ReplyOutput
	w.mustCall(t, "POST", "/api/v1/questions/"+x.question+"/answer", w.maiToken,
		spec.AnswerInput{PostID: x.post, Verdict: spec.VerdictApprove}, &reply)
	var trace spec.Trace
	w.mustCall(t, "GET", "/api/v1/artifacts/"+x.page+"/trace", w.anaToken, nil, &trace)
	for _, line := range trace.Lines {
		if line.SubjectKind == librarydomain.SubjectReply && line.SubjectID == reply.ReplyID {
			if line.Action != librarydomain.TraceApproved || line.Person == nil || line.Person.Handle != "mai" {
				t.Errorf("approval by mai recorded as %s by %+v", line.Action, line.Person)
			}
			return
		}
	}
	t.Fatal("no trace of the approval")
}

func TestAnEditorCannotAttachWorkKeptToOneMachine(t *testing.T) {
	w := newTogether(t)
	x := w.edits(t, w.work(t, false))
	id, _ := w.sharedNote(t, w.anaToken, "One computer")
	w.place(t, w.ana, id, w.mai, librarydomain.RoleView, librarydomain.ShareIn)
	rule, err := permissiondomain.NewRule(permissiondomain.RuleMachine, w.machine)
	w.must(t, err)
	w.must(t, w.Store.Library().SaveArtifactSetting(t.Context(), w.ana, permissiondomain.Setting{ArtifactID: id, Rule: rule}))
	code, e := w.call(t, "POST", "/api/v1/replies", w.maiToken,
		spec.ReplyInput{PostID: x.post, Kind: spec.ReplyNote, Text: "see", Artifacts: []string{id}}, nil)
	if code != 403 || e.Reason != kernel.ReasonOwnerOnly || w.granted(t, id) != 0 {
		t.Errorf("one machine: %d %+v, grants %d", code, e, w.granted(t, id))
	}
}

func TestRestoringAnAttachmentAfterItsSenderLeft(t *testing.T) {
	w := newTogether(t)
	x := w.edits(t, w.work(t, false))
	id, _ := w.sharedNote(t, w.anaToken, "Attached")
	w.place(t, w.ana, id, w.mai, librarydomain.RoleView, librarydomain.ShareIn)
	w.mustCall(t, "POST", "/api/v1/replies", w.maiToken,
		spec.ReplyInput{PostID: x.post, Kind: spec.ReplyNote, Text: "see", Artifacts: []string{id}}, nil)
	if w.granted(t, id) != 1 {
		t.Fatal("the reply gave no access")
	}
	w.must(t, w.Library.Delete(t.Context(), w.ana, id))
	w.mustCall(t, "DELETE", "/api/v1/shared-artifacts/"+x.page, w.maiToken, nil, nil)
	w.must(t, w.Library.Restore(t.Context(), w.ana, id))
	if n := w.granted(t, id); n != 0 {
		t.Errorf("restoring the attachment brought back %d grants", n)
	}
}

func TestAnEditorsQueuedCommentIsUnreadForTheOwner(t *testing.T) {
	w := newTogether(t)
	x := w.edits(t, w.work(t, false))
	w.mustCall(t, "POST", "/api/v1/threads/"+x.page+"/read", w.anaToken, nil, nil)
	w.Clock.Advance(time.Minute)
	w.mustCall(t, "POST", "/api/v1/threads/"+x.page+"/answers", w.maiToken, spec.SendAnswersInput{
		SendID: "send-0001", Comments: []spec.QueuedComment{{PostID: x.post, Kind: spec.ReplyNote, Text: "nice"}},
	}, nil)
	for who, token := range map[string]string{"ana": w.anaToken, "mai": w.maiToken} {
		code, v, e := w.view(t, x.page, token, spec.ShowsAuthors)
		if code != 200 || v.Thread.Unread != (who == "ana") {
			t.Errorf("%s: %d %+v, unread %v", who, code, e, v.Thread.Unread)
		}
	}
}
