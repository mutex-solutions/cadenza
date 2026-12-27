// Prepare fresh questions and decisions outside the timed calls.

package harness

import (
	"context"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

const batchCalls = setupQuestions / 2

func answerActions() []Action {
	return []Action{
		{Name: "withdraw", Endpoint: "withdraw", Setup: openQuestions, SetupFor: setupQuestions, Call: func(w *World, i int) Call {
			id := w.queue[i%setupQuestions]
			return Call{Method: "POST", Path: "/api/v1/questions/withdraw", Token: w.probe.key, Body: spec.WithdrawInput{IDs: []string{id}},
				Then: func([]byte) { w.asked.forget(w.probe.key, id) }}
		}},
		{Name: "reply-take-back", Endpoint: "reply-take-back", Setup: ownerNotes, Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/replies/" + w.queue[i] + "/take-back", Token: w.owner}
		}},
		{Name: "send-answers", Endpoint: "send-answers", Setup: questionPairs, SetupFor: batchCalls, Call: sendPair},
		{Name: "post-answers", Endpoint: "post-answers", Setup: answeredPair, Call: func(w *World, _ int) Call {
			return Call{Method: "GET", Path: "/api/v1/posts/" + w.batches[0].PostID + "/answers?timeout=0", Token: w.probe.key}
		}},
		{Name: "access-request-wait", Endpoint: "access-request-wait", Setup: decidedRequest, Call: func(w *World, _ int) Call {
			return Call{Method: "GET", Path: "/api/v1/access-requests/" + w.queue[0] + "/wait", Token: w.queue[1]}
		}},
	}
}

func questionPairs(ctx context.Context, w *World, n int) error {
	w.batches = w.batches[:0]
	for i := range n {
		in := w.postInput("Next steps", w.fixtureFor(i).id)
		in.Questions = []spec.PostQuestion{{Key: "start", Text: "When should we start?"}, {Key: "who", Text: "Who will review?"}}
		var post spec.ShowOutput
		if _, err := w.c.Do(ctx, Call{Method: "POST", Path: "/api/v1/posts", Token: w.probe.key, Body: in}, &post); err != nil {
			return err
		}
		w.asked.add(&w.asked.kept, w.probe.key, post.QuestionIDs...)
		if len(post.QuestionIDs) != 2 {
			return fmt.Errorf("post has %d questions, want two", len(post.QuestionIDs))
		}
		w.batches = append(w.batches, post)
	}
	return nil
}

func sendPair(w *World, i int) Call {
	post := w.batches[i%batchCalls]
	ids := post.QuestionIDs
	in := spec.SendAnswersInput{SendID: fmt.Sprintf("%s-send-%d", w.run, w.seq.Add(1)), Answers: []spec.QueuedAnswer{
		{QuestionID: ids[0], Text: "Tomorrow"}, {QuestionID: ids[1], Text: "The editor"},
	}}
	return Call{Method: "POST", Path: "/api/v1/threads/" + post.ThreadID + "/answers", Token: w.owner, Body: in, Then: func([]byte) {
		for _, id := range ids {
			w.asked.forget(w.probe.key, id)
		}
	}}
}

func answeredPair(ctx context.Context, w *World, _ int) error {
	if err := questionPairs(ctx, w, 1); err != nil {
		return err
	}
	_, err := w.c.Do(ctx, sendPair(w, 0), nil)
	return err
}

func decidedRequest(ctx context.Context, w *World, _ int) error {
	key, err := w.mint(ctx, 0, "codex", fmt.Sprintf("%s-access-%d", w.run, w.seq.Add(1)))
	if err != nil {
		return err
	}
	var out spec.OpenRequestOutput
	ask := Call{Method: "POST", Path: "/api/v1/artifacts/" + w.fixtureFor(0).id + "/request", Token: key, Body: spec.OpenRequestInput{Edit: true, Reason: "To add a version"}}
	if _, err := w.c.Do(ctx, ask, &out); err != nil {
		return err
	}
	if out.RequestID == "" {
		return fmt.Errorf("no access request to decide: %s", out.Status)
	}
	w.queue = []string{out.RequestID, key}
	_, err = w.c.Do(ctx, Call{Method: "POST", Path: "/api/v1/access-requests/" + out.RequestID + "/decide", Token: w.owner, Body: spec.DecideInput{Decision: spec.DecisionAllowEdit}}, nil)
	return err
}

// An empty inbox also checks for unread replies in older sessions. Their
// number varies with library size. Compare the same pending reply instead.
func pendingReply(ctx context.Context, w *World, _ int) error {
	key, err := w.mint(ctx, 0, "codex", fmt.Sprintf("%s-inbox-%d", w.run, w.seq.Add(1)))
	if err != nil {
		return err
	}
	in := w.postInput("Please check", "")
	in.NewThread = true
	var post spec.ShowOutput
	if _, err := w.c.Do(ctx, Call{Method: "POST", Path: "/api/v1/posts", Token: key, Body: in}, &post); err != nil {
		return err
	}
	w.queue = []string{key}
	_, err = w.c.Do(ctx, Call{Method: "POST", Path: "/api/v1/replies", Token: w.owner, Body: spec.ReplyInput{PostID: post.PostID, Kind: spec.ReplyNote, Text: "Looks good."}}, nil)
	return err
}
