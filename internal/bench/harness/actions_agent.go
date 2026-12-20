package harness

import (
	"context"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// agentActions are what agents do (post, ask, wait, read replies) and the
// owner's answers to them. Expected load: twenty agents, each posting about
// every five seconds and checking for replies as often.
func agentActions() []Action {
	return []Action{
		agentAction("post", "post", 4, func(w *World, a agent, thread string, _ int) Call {
			return Call{Method: "POST", Path: "/api/v1/posts", Token: a.key, Body: w.postInput("Next round", thread)}
		}),
		agentAction("post-new", "post", 0.3, func(w *World, a agent, _ string, i int) Call {
			in := w.postInput(fmt.Sprintf("New task %d", i), "")
			in.NewThread = true
			return Call{Method: "POST", Path: "/api/v1/posts", Token: a.key, Body: in}
		}),
		// ask is a question about a version the agent posted (ask --about),
		// the usual kind; ask-decision is one on its own, which also posts a
		// decision version, so it is measured apart.
		{Name: "ask", Endpoint: "ask", Rate: 0.3, Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/questions", Token: w.probe.key, Body: w.askAbout(w.fixtureFor(i), i)}
		}, Background: func(w *World, i int) Call {
			a := w.agentFor(i)
			return Call{Method: "POST", Path: "/api/v1/questions", Token: a.key, Body: w.askInput(a.threads[(i/len(w.agents))%len(a.threads)])}
		}},
		agentAction("ask-decision", "ask", 0.05, func(w *World, a agent, thread string, _ int) Call {
			return Call{Method: "POST", Path: "/api/v1/questions", Token: a.key, Body: w.askInput(thread)}
		}),
		agentAction("inbox", "inbox", 4, func(_ *World, a agent, _ string, _ int) Call {
			return Call{Method: "GET", Path: "/api/v1/responses", Token: a.key}
		}),
		agentAction("responses-ack", "responses-ack", 0.5, func(_ *World, a agent, _ string, _ int) Call {
			return Call{Method: "POST", Path: "/api/v1/responses/ack", Token: a.key, Body: spec.AckInput{}}
		}),
		agentAction("agent-threads", "threads", 0.7, func(_ *World, a agent, _ string, _ int) Call {
			return Call{Method: "GET", Path: "/api/v1/threads", Token: a.key}
		}),
		{Name: "done", Endpoint: "done", Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/threads/" + w.fixtureFor(i).id + "/done", Token: w.probe.key, Body: spec.DoneInput{}}
		}},
		{Name: "answer", Endpoint: "answer", Setup: openQuestions, Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/questions/" + w.queue[i] + "/answer", Token: w.owner,
				Body: spec.AnswerInput{Choice: "b", Text: "go ahead"}}
		}},
		{Name: "dismiss", Endpoint: "dismiss", Setup: openQuestions, Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/questions/" + w.queue[i] + "/dismiss", Token: w.owner}
		}},
		{Name: "wait", Endpoint: "wait", Setup: answeredQuestions, Call: func(w *World, i int) Call {
			return Call{Method: "GET", Path: "/api/v1/questions/" + w.queue[i] + "/wait?timeout=0", Token: w.probe.key}
		}},
		{Name: "add-reply", Endpoint: "add-reply", Rate: 0.2, Call: func(w *World, i int) Call {
			f := w.fixtureFor(i)
			return Call{Method: "POST", Path: "/api/v1/replies", Token: w.owner,
				Body: spec.ReplyInput{PostID: f.posts[i%len(f.posts)], Kind: spec.ReplyNote, Text: "Looks good; one nit."}}
		}},
		{Name: "reply", Endpoint: "reply", Setup: ownerNotes, Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/replies/" + w.queue[i] + "/agent-reply", Token: w.probe.key,
				Body: spec.AgentReplyInput{Text: "Fixed in the next round."}}
		}},
	}
}

// agentAction is an agent call: measured as the probe agent on its fixtures,
// and in the background mix as the twenty agents on their own open threads.
func agentAction(name, endpoint string, rate float64, call func(w *World, a agent, thread string, i int) Call) Action {
	return Action{Name: name, Endpoint: endpoint, Rate: rate,
		Call: func(w *World, i int) Call { return call(w, w.probe, w.fixtureFor(i).id, i) },
		Background: func(w *World, i int) Call {
			// Spread each agent's calls over all its open threads, so no one
			// thread grows without bound during long runs.
			a := w.agentFor(i)
			return call(w, a, a.threads[(i/len(w.agents))%len(a.threads)], i)
		}}
}

func (w *World) askInput(threadID string) spec.AskInput {
	return spec.AskInput{ThreadID: threadID, Text: "Which **option**?", Choices: []string{"a", "b"},
		Why: "the next step depends on it", IfYes: "go on", IfNo: "stop",
		RetryID: fmt.Sprintf("%s-q%d", w.run, w.seq.Add(1))}
}

// askAbout is a question about one of the fixture's versions.
func (w *World) askAbout(f fixture, i int) spec.AskInput {
	return spec.AskInput{ThreadID: f.id, PostID: f.posts[i%len(f.posts)], Text: "Which **option**?", Choices: []string{"a", "b"},
		RetryID: fmt.Sprintf("%s-q%d", w.run, w.seq.Add(1))}
}

// openQuestions has the probe agent ask n questions on the fixtures.
func openQuestions(ctx context.Context, w *World, n int) error {
	w.queue = w.queue[:0]
	for i := range n {
		var out spec.AskOutput
		in := w.askAbout(w.fixtureFor(i), i)
		if _, err := w.c.Do(ctx, Call{Method: "POST", Path: "/api/v1/questions", Token: w.probe.key, Body: in}, &out); err != nil {
			return err
		}
		w.queue = append(w.queue, out.QuestionID)
	}
	return nil
}

// answeredQuestions makes n questions the owner has answered.
func answeredQuestions(ctx context.Context, w *World, n int) error {
	if err := openQuestions(ctx, w, n); err != nil {
		return err
	}
	for _, id := range w.queue {
		call := Call{Method: "POST", Path: "/api/v1/questions/" + id + "/answer", Token: w.owner, Body: spec.AnswerInput{Choice: "a"}}
		if _, err := w.c.Do(ctx, call, nil); err != nil {
			return err
		}
	}
	return nil
}

// ownerNotes leaves n owner notes on the probe agent's fixture posts.
func ownerNotes(ctx context.Context, w *World, n int) error {
	w.queue = w.queue[:0]
	for i := range n {
		f := w.fixtureFor(i)
		var out spec.ReplyOutput
		call := Call{Method: "POST", Path: "/api/v1/replies", Token: w.owner,
			Body: spec.ReplyInput{PostID: f.posts[i%len(f.posts)], Kind: spec.ReplyNote, Text: "Please check the spacing."}}
		if _, err := w.c.Do(ctx, call, &out); err != nil {
			return err
		}
		w.queue = append(w.queue, out.ReplyID)
	}
	return nil
}
