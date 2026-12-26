package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Questions sent with a post (`post --ask`), taking them back (`withdraw`)
// and waiting for all answers of one post (`wait p_…`).

// postPrefix starts a post's id.
const postPrefix = "p_"

// questionsKey is where a data file holds the questions of its post.
const questionsKey = "$questions"

// askExample is a list of questions that works as it stands; askOptional are
// the fields each question may also have.
const (
	askExample  = `[{"text":"Which colour?","choices":["Blue","Green"]}]`
	askOptional = "recommend (one of the choices), reason, proposal, at, key and group"
)

const askFix = "pass --ask '" + askExample + "' or --ask @questions.json; each question may also have " + askOptional

// takeQuestions reads the questions sent with a post: --ask (a JSON list,
// inline, @file or -), or the "$questions" key of --data, which it takes out
// so the rest is checked as the post's content.
func (a *App) takeQuestions(f *flags) ([]spec.PostQuestion, error) {
	var inData json.RawMessage
	if v := f.str("data"); v != "" {
		raw, err := a.readData(v)
		if err != nil {
			return nil, err
		}
		var obj map[string]json.RawMessage
		if json.Unmarshal(raw, &obj) == nil && obj[questionsKey] != nil {
			inData = obj[questionsKey]
			delete(obj, questionsKey)
			raw, _ = json.Marshal(obj)
		}
		// Read once: stdin can't be read again when the post is built.
		f.values["data"] = []string{string(raw)}
	}
	ask := f.str("ask")
	switch {
	case ask != "" && inData != nil:
		return nil, kernel.Invalid("questions come from --ask or from %q in --data, not both", questionsKey).WithFix("keep one of the two")
	case ask != "":
		raw, err := a.readData(ask)
		if err != nil {
			return nil, kernel.Invalid("--ask is not valid JSON").WithFix("%s", askFix)
		}
		return parseQuestions("--ask", raw)
	case inData != nil:
		return parseQuestions(questionsKey, inData)
	}
	return nil, nil
}

func parseQuestions(from string, raw json.RawMessage) ([]spec.PostQuestion, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var qs []spec.PostQuestion
	if err := dec.Decode(&qs); err != nil {
		if n := mcptools.PlainQuestion(raw); n > 0 {
			return nil, kernel.Invalid("%s: question %d is plain text", from, n).WithFix(`write each question as {"text": "…"}`)
		}
		return nil, kernel.Invalid("%s is not a list of questions: %v", from, err).WithFix("%s", askFix)
	}
	if len(qs) == 0 {
		return nil, kernel.Invalid("%s has no question", from).WithFix("%s", askFix)
	}
	return qs, nil
}

// canAsk checks, before a post's files are uploaded, that its questions can
// go with it.
func (c *client) canAsk(ctx context.Context, qs []spec.PostQuestion) error {
	if len(qs) == 0 {
		return nil
	}
	if len(qs) > spec.MaxPostQuestions {
		return kernel.Invalid("%d questions are more than the %d one post can ask", len(qs), spec.MaxPostQuestions).
			WithFix("join questions that belong together, or split the work into two posts")
	}
	return c.needQuestions(ctx, "questions sent with a post")
}

// withQuestions adds qs to a post that is ready to send. auto says the retry
// id was made from the input, so it is made again with the questions in it.
func (c *client) withQuestions(in *spec.ShowInput, qs []spec.PostQuestion, auto bool) {
	if len(qs) == 0 {
		return
	}
	in.Questions = mcptools.RedactQuestions(qs)
	if auto {
		in.RetryID = retryID(c.sess.ID, "post", *in)
	}
}

// canAskThis refuses, on a server that would drop them, what a question asked
// on its own says besides its text and choices.
func (c *client) canAskThis(ctx context.Context, in spec.AskInput) error {
	if in.At+in.Recommend+in.Reason+in.Proposal+in.Key+in.Group == "" {
		return nil
	}
	return c.needQuestions(ctx, "a place, a recommendation, a reason or a proposal")
}

func (c *client) withdraw(ctx context.Context, ids []string) (spec.WithdrawOutput, error) {
	var out spec.WithdrawOutput
	if err := c.needQuestions(ctx, "taking questions back"); err != nil {
		return out, err
	}
	return out, c.call(ctx, "withdraw", nil, nil, spec.WithdrawInput{IDs: ids}, &out)
}

// version asks the server what it is and can do.
func (c *client) version(ctx context.Context) (v spec.Version, err error) {
	return v, c.a.do(ctx, c.server, "version", nil, nil, "", nil, &v)
}

// needQuestions refuses what a server from before questions came with posts
// would ignore without saying so.
func (c *client) needQuestions(ctx context.Context, what string) error {
	v, err := c.version(ctx)
	if err != nil {
		return err
	}
	if slices.Contains(v.Features, spec.FeatureQuestions) {
		return nil
	}
	return kernel.Invalid("this server (%s) is too old for %s; nothing was sent", v.Server, what).
		WithFix("ask one question at a time with `cadenza ask`, or update the server")
}

// questionsNext tells the agent how to get the answers of a post's questions,
// or that an earlier post returned again has a question that is closed.
func questionsNext(out spec.ShowOutput) string {
	if len(out.QuestionIDs) == 0 {
		return postNext(out)
	}
	return "keep working; run `cadenza wait " + out.PostID + "` in the background to get the answers"
}

func cmdWithdraw(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("withdraw", args)
	if err != nil {
		return err
	}
	if len(f.pos) == 0 {
		return kernel.Invalid("withdraw needs a question id or a post id").WithFix("cadenza withdraw q_… [q_…], or cadenza withdraw p_… for every open question of that post")
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	out, err := c.withdraw(ctx, f.pos)
	if err != nil {
		return err
	}
	return a.print(out)
}

// waitPost waits until no question the session asked on post id is open, or
// limit passes unless forever, and prints every answer.
func (a *App) waitPost(ctx context.Context, c *client, id string, limit time.Duration, forever bool) error {
	out, err := c.waitAnswers(ctx, id, limit, forever)
	if err != nil {
		return a.openFailed(err)
	}
	if out.Status == spec.AnswersClosed {
		return a.exit(out, spec.ExitAnswered)
	}
	return a.exit(out, spec.ExitStillOpen)
}

// waitAnswers polls until the wait is over. Only then are the answers' files
// saved and the answers acknowledged: until the agent gets them, the inbox
// still offers them and your human can take them back.
func (c *client) waitAnswers(ctx context.Context, id string, limit time.Duration, forever bool) (spec.PostAnswers, error) {
	deadline := time.Now().Add(limit)
	retry := pollRetry{delay: waitRetryInitial}
	gone := 0
	for {
		hold := serverWait
		if !forever {
			hold = max(min(hold, time.Until(deadline)), 0)
		}
		q := url.Values{"timeout": {strconv.Itoa(int(retry.hold(hold).Round(time.Second) / time.Second))}}
		var out spec.PostAnswers
		err := c.poll(ctx, "post-answers", id, q, &out, &out.Status)
		if kernel.Is(err, kernel.KindNotFound) && !kernel.HasReason(err, kernel.ReasonDeleted) {
			// An older server doesn't know the call. Asked only now: a server
			// that restarts must not end the wait.
			if old := c.needQuestions(ctx, "waiting on a post"); kernel.Is(old, kernel.KindInvalid) {
				return out, old
			}
			return out, err
		}
		if err == nil {
			if out.Status != spec.AnswersClosed && (forever || time.Now().Before(deadline)) {
				retry.ok()
				continue
			}
			err = c.pickUp(ctx, &out)
			if err == nil {
				return out, nil
			}
			if gone++; kernel.Is(err, kernel.KindNotFound) && gone < waitMaxFailures {
				// Your human took one back at that moment: read the state again.
				continue
			}
		}
		if rerr := retry.fail(ctx, c.a, "wait poll", err, deadline, !forever); rerr != nil {
			return out, rerr
		}
	}
}

// pickUp saves the files of out's answers and acknowledges all of them, or
// none when one is gone. Repeating it is safe.
func (c *client) pickUp(ctx context.Context, out *spec.PostAnswers) error {
	files := 0
	for _, it := range out.Items {
		if it.Answer == nil {
			continue
		}
		files += len(it.Answer.Files)
		if err := c.a.saveResponseFiles(ctx, it.Answer); err != nil {
			if kernel.Is(err, kernel.KindUnavailable) {
				return err
			}
			c.a.warnResponseSave(it.Answer.ID, err)
		}
	}
	out.NextStep = media.WithFilesStep(out.NextStep, files) // an older server doesn't say it
	if out.Status != spec.AnswersOpen {
		c.isReady(ctx, *out)
	}
	ids := mcptools.PickedUp(*out)
	err := c.acknowledge(ctx, ids, mcptools.MaxAckReplies)
	if kernel.Is(err, kernel.KindInvalid) && len(ids) > mcptools.MaxAckRepliesOld {
		return c.acknowledge(ctx, ids, mcptools.MaxAckRepliesOld) // an older server takes fewer at once
	}
	return err
}

// acknowledge marks the replies ids picked up, at most limit in one call.
func (c *client) acknowledge(ctx context.Context, ids []string, limit int) error {
	for part := range slices.Chunk(ids, limit) {
		if err := c.call(ctx, "responses-ack", nil, nil, spec.AckInput{ReplyIDs: part}, nil); err != nil {
			return err
		}
	}
	return nil
}

// isPost reports whether id names a post.
func isPost(id string) bool { return strings.HasPrefix(id, postPrefix) }
