package httpapi_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestRetryOfAMembersBatchDoesNotUndoTheOwnersTakeBack(t *testing.T) {
	w := newTogether(t)
	x := w.edits(t, w.work(t, false))
	path := "/api/v1/threads/" + x.page + "/answers"
	in := spec.SendAnswersInput{SendID: "send-0002", Answers: []spec.QueuedAnswer{{QuestionID: x.question, Text: "Wait for parts"}}}
	var sent, retry spec.SendAnswersOutput
	w.mustCall(t, "POST", path, w.maiToken, in, &sent)
	w.mustCall(t, "POST", "/api/v1/replies/"+sent.Replies[0].ReplyID+"/take-back", w.anaToken, nil, nil)
	w.mustCall(t, "POST", path, w.maiToken, in, &retry)
	code, view, _ := w.view(t, x.page, w.maiToken, spec.ShowsAuthors)
	if code != 200 || len(view.Questions) != 1 || view.Questions[0].Status != "open" || len(view.Replies) != 1 {
		t.Fatalf("expected the open question and only the original comment: %+v", view)
	}
	if !retry.Replayed || len(retry.Replies) != 1 || retry.Replies[0].ReplyID != sent.Replies[0].ReplyID {
		t.Fatalf("expected the original receipt, got %+v", retry)
	}
}

func TestOnlyTheSenderCanMatchASharedAnswerAfterALostResponse(t *testing.T) {
	w := newTogether(t)
	x := w.edits(t, w.work(t, false))
	in := spec.SendAnswersInput{SendID: "send-0001", Answers: []spec.QueuedAnswer{{QuestionID: x.question, Text: "wait"}}}
	w.mustCall(t, "POST", "/api/v1/threads/"+x.page+"/answers", w.maiToken, in, nil)
	_, other := w.Person(t, "khoa")
	w.place(t, w.ana, x.page, w.accountOf(t, other), librarydomain.RoleEdit, librarydomain.ShareIn)
	for _, reader := range []struct{ name, token, want string }{
		{"sender", w.maiToken, in.SendID}, {"owner", w.anaToken, ""}, {"other editor", other, ""},
	} {
		code, v, e := w.view(t, x.page, reader.token, spec.ShowsAuthors)
		if code != 200 || len(v.Replies) != 2 || v.Replies[1].Text != "wait" {
			t.Fatalf("%s: %d %+v, replies %+v", reader.name, code, e, v.Replies)
		}
		if got := v.Replies[1].SendID; got != reader.want {
			t.Errorf("%s sees send_id %q, want %q", reader.name, got, reader.want)
		}
	}
}

func TestTheOwnersAgentGetsAGroupNotTheMembersReceipt(t *testing.T) {
	w := newTogether(t)
	x := w.edits(t, w.work(t, false))
	in := spec.SendAnswersInput{SendID: "send-0003", Answers: []spec.QueuedAnswer{{QuestionID: x.question, Text: "wait"}},
		Comments: []spec.QueuedComment{{Kind: "note", PostID: x.post, Text: "more"}}}
	w.mustCall(t, "POST", "/api/v1/threads/"+x.page+"/answers", w.maiToken, in, nil)
	var got spec.ResponsesOutput
	w.mustCall(t, "GET", "/api/v1/responses", w.agentKey, nil, &got)
	if len(got.Items) < 2 {
		t.Fatal("missing replies")
	}
	last := got.Items[len(got.Items)-2:]
	if id := last[0].SendID; id == "" || id == in.SendID || id != last[1].SendID {
		t.Errorf("agent got send ids %q and %q", id, last[1].SendID)
	}
}
