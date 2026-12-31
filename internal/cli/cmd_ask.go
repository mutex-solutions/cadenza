package cli

import (
	"context"
	"errors"
	"math"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func cmdAsk(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("ask", args)
	if err != nil {
		return err
	}
	text := strings.Join(f.pos, " ")
	if f.str("text") != "" {
		a.deprecated("--text", "the question as the first argument")
		text = f.str("text")
	}
	about := f.str("about")
	if f.str("post") != "" {
		a.deprecated("--post", "--about")
		if about == "" {
			about = f.str("post")
		}
	}
	artifact := a.artifactFlag(f)
	if strings.TrimSpace(text) == "" {
		return kernel.Invalid("the question is empty").WithFix(`cadenza ask "your question" [--choice A --choice B]`)
	}
	if err := checkRetryID(f.str("retry-id")); err != nil {
		return err
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	in := spec.AskInput{ThreadID: artifact, PostID: about, Why: media.Redact(f.str("why")), IfYes: media.Redact(f.str("if-yes")), IfNo: media.Redact(f.str("if-no")), Text: media.Redact(text), Choices: media.RedactAll(f.all("choice")),
		Waiting: f.bool("waiting"), Replaces: f.str("replaces"), Notify: media.Redact(f.str("notify-title")), NewThread: f.bool("new"),
		Title: media.Redact(f.str("title")), Review: f.bool("review"), RetryID: f.str("retry-id"),
		At: f.str("at"), Recommend: media.Redact(f.str("recommend")), Reason: media.Redact(f.str("reason")), Proposal: media.Redact(f.str("proposal"))}
	if err := c.canAskThis(ctx, in); err != nil {
		return err
	}
	if in.RetryID == "" {
		// Saying that you are blocked is no other question.
		same := in
		same.Waiting = false
		in.RetryID = retryID(c.sess.ID, "ask", same)
	}
	var out spec.AskOutput
	if err := c.call(ctx, "ask", nil, nil, in, &out); err != nil {
		return err
	}
	return a.print(asked{Question: out.QuestionID, Thread: out.ThreadID, URL: out.URL, Warnings: out.Warnings, Next: waitNext(out.QuestionID)})
}

// asked is what `cadenza ask` prints.
type asked struct {
	Question string   `json:"question"`
	Thread   string   `json:"thread"`
	URL      string   `json:"url"`
	Warnings []string `json:"warnings,omitempty"`
	Next     string   `json:"next"`
}

// checkRetryID refuses an ask's own --retry-id that looks like one made
// automatically: the server asks again under those after the agent
// picks up the answer, so the retry would not return the first question.
func checkRetryID(id string) error {
	for _, prefix := range []string{"cli-", "auto-"} {
		if strings.HasPrefix(id, prefix) {
			return kernel.Invalid("--retry-id can't start with %s, which marks ids made automatically", prefix).
				WithFix("use another id, such as --retry-id my-%s", id)
		}
	}
	return nil
}

// serverWait is how long one wait request is held by the server.
const serverWait = 25 * time.Second

// The server holds for whole seconds. A local wait can end first, before the
// server returns its still-waiting response. Never acknowledge on this path.
func stillWaiting(id string, out any) {
	switch v := out.(type) {
	case *spec.WaitOutput:
		*v = spec.WaitOutput{QuestionID: id, Status: spec.QuestionOpen}
	case *spec.PostAnswers:
		*v = spec.PostAnswers{PostID: id, Status: spec.AnswersOpen}
	case *spec.AgentShareOutput:
		*v = spec.AgentShareOutput{RequestID: id, Status: spec.ShareWaiting}
	case *spec.OpenRequestOutput:
		*v = spec.OpenRequestOutput{RequestID: id, Status: spec.OpenWaiting}
	}
}

type pollWindow struct {
	deadline  time.Time
	limited   bool
	immediate bool // check once after a deletion, without holding
}

const (
	// Allow for ordinary timer and transport delays after a held call.
	lateBy = time.Second
	// lastReadLimit bounds the one read after that.
	lastReadLimit = 5 * time.Second
)

// poll makes one held call, and one more if the process stood still
// (afterPause); status points at out's status.
func (c *client) poll(ctx context.Context, name, id string, window pollWindow, out any, status *string) error {
	start := time.Now()
	err := c.pollOnce(ctx, name, id, window, out, status)
	if !start.Before(window.deadline) {
		return err // it was asked after the deadline, so it is not old
	}
	// A full server hold can end well before the local deadline.
	// Measure lateness from the poll we expected back, not the entire wait.
	due := start.Add(serverWait)
	if window.deadline.Before(due) {
		due = window.deadline
	}
	return c.afterPause(ctx, polled{name, id, out, status, err}, window, due)
}

// polled is a poll that ended: its call, what it brought and its error.
type polled struct {
	name, id string
	out      any
	status   *string
	err      error
}

// afterPause is what the poll p comes to. If the process stood
// still past the deadline, the poll was cut off or brought the state from
// before, and the answer may be there: it reads once more, not held.
func (c *client) afterPause(ctx context.Context, p polled, window pollWindow, due time.Time) error {
	goesOn := p.err == nil && (*p.status == spec.QuestionOpen || *p.status == spec.ShareWaiting) || away(p.err)
	now := time.Now()
	if !window.limited || !goesOn || now.Before(window.deadline) || now.Sub(due) < lateBy || ctx.Err() != nil {
		return p.err
	}
	reflect.ValueOf(p.out).Elem().SetZero() // nothing of the old state may stay in the new one
	last := pollWindow{deadline: time.Now().Add(lastReadLimit), limited: true, immediate: true}
	again := c.pollOnce(ctx, p.name, p.id, last, p.out, p.status)
	if p.err == nil && away(again) {
		stillWaiting(p.id, p.out)
		return nil
	}
	return again
}

// pollOnce is one held call. Servers up to v0.3.1 end it with an empty answer
// when they stop: that is no answer, so it is retried like an unreachable
// server.
func (c *client) pollOnce(ctx context.Context, name, id string, window pollWindow, out any, status *string) error {
	hold := serverWait
	request := ctx
	if window.limited {
		hold = min(hold, max(time.Until(window.deadline), 0))
		if hold > 0 {
			var cancel context.CancelFunc
			request, cancel = context.WithDeadline(ctx, window.deadline)
			defer cancel()
		}
	}
	if window.immediate {
		hold = 0
	}
	q := url.Values{"timeout": {strconv.Itoa(int(math.Ceil(hold.Seconds())))}}
	if err := c.call(request, name, map[string]string{"id": id}, q, nil, out); err != nil {
		if errors.Is(request.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			stillWaiting(id, out)
			return nil
		}
		return err
	}
	if *status == "" {
		return kernel.Unavailable("the server ended the wait without an answer")
	}
	return nil
}

func cmdWait(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("wait", args)
	if err != nil {
		return err
	}
	if len(f.pos) != 1 {
		return kernel.Invalid("wait needs one question or request id").WithFix("cadenza wait q_… [--timeout 10m]")
	}
	if err := waitable(f.pos[0]); err != nil {
		return err
	}
	limit, forever, err := parseTimeout(f.str("timeout"))
	if err != nil {
		return err
	}
	c, limit, err := a.waitClient(ctx, f, limit, forever)
	if err != nil {
		return err
	}
	if strings.HasPrefix(f.pos[0], spec.PublishRequestPrefix) {
		return a.waitShared(ctx, c, f.pos[0], limit, forever)
	}
	if isPost(f.pos[0]) {
		return a.waitPost(ctx, c, f.pos[0], limit, forever, f.bool("brief"))
	}
	out, err := c.waitAnswer(ctx, f.pos[0], limit, forever)
	if err != nil {
		return a.openFailed(c.askedUnnamed(err, f.pos[0]))
	}
	switch out.Status {
	case spec.QuestionAnswered:
		return a.exit(out, spec.ExitAnswered)
	case spec.QuestionDismissed, spec.QuestionWithdrawn:
		return a.exit(out, spec.ExitDismissed)
	case spec.QuestionReplaced:
		return a.exit(waited{WaitOutput: out, Next: replacedNext(out.ReplacedBy)}, spec.ExitReplaced)
	}
	return a.exit(waited{WaitOutput: out, Next: stoppedNext(f.pos[0], " without collecting an answer", "check `cadenza inbox`, or ")}, spec.ExitStillOpen)
}

// stoppedNext says that the wait on id ended before what it waited for, and
// how to get that. check is what else has it: the inbox has answers, but not
// what became of a request to share.
func stoppedNext(id, how, check string) string {
	again := "wait again"
	if hintID(id) {
		again = "run `cadenza wait " + id + "` again"
	}
	return "stopped waiting at your timeout" + how + "; " + check + again
}

// waitable refuses an id wait can't take, saying what does wait for it.
func waitable(id string) error {
	if err := mcptools.NotAnArtifact(id); err != nil {
		return err
	}
	if strings.HasPrefix(id, "ar_") {
		return kernel.Invalid("%s is a request to read an artifact; wait takes a question (q_…) or a share request (pr_…)", id).
			WithFix("run `cadenza open <artifact id> --wait`: it waits for your human, then prints the artifact")
	}
	return nil
}

// waited is what wait prints for a question that has no answer: it was
// replaced, or the wait stopped.
type waited struct {
	spec.WaitOutput
	Next string `json:"next,omitempty"`
}

// replacedNext says what to do when a new version, not a new question,
// replaced a review: nothing waits for an answer any more.
func replacedNext(by string) string {
	if !strings.HasPrefix(by, "p_") || !hintID(by) {
		return ""
	}
	return "a newer version (" + by + ") without --review closed this review, so nobody will answer it; " +
		"post the next version with --review to ask for your human's OK again"
}

// waitClient is agentClient for a wait: a session without a key gets one also
// from a server that is restarting. It returns what is left of limit.
func (a *App) waitClient(ctx context.Context, f *flags, limit time.Duration, forever bool) (*client, time.Duration, error) {
	deadline := time.Now().Add(limit)
	retry := pollRetry{delay: waitRetryInitial}
	for {
		c, err := a.agentClient(ctx, f)
		if err == nil {
			return c, max(time.Until(deadline), 0), nil
		}
		if rerr := retry.fail(ctx, a, "connecting", err, deadline, !forever); rerr != nil {
			return nil, 0, rerr
		}
	}
}

// Reserve part of the last hold for one unheld read. A local timeout
// can hide a deletion or discard the answers already in on a post.
func (c *client) pollAnswers(ctx context.Context, name, id string, window pollWindow, out any, status *string) (last bool, err error) {
	left := time.Until(window.deadline)
	if !window.limited || window.immediate || left <= 0 || left > serverWait {
		return false, c.poll(ctx, name, id, window, out, status)
	}
	hold := window
	hold.deadline = window.deadline.Add(-min(left/4, 500*time.Millisecond))
	err = c.pollOnce(ctx, name, id, hold, out, status)
	// The server rounds this last hold up to whole seconds.
	err = c.afterPause(ctx, polled{name, id, out, status, err}, window, hold.deadline)
	if err != nil || *status != spec.QuestionOpen || time.Now().Before(hold.deadline) {
		return false, err
	}
	if post, ok := out.(*spec.PostAnswers); ok && post.Items != nil || !time.Now().Before(window.deadline) {
		return true, nil
	}
	window.immediate = true
	*status = "" // discard the synthetic status before decoding
	return true, c.poll(ctx, name, id, window, out, status)
}

// waitAnswer waits until question id is no longer open, or limit passes
// unless forever, one held call at a time; an answer's files are saved. A
// poll that fails because the server is briefly unreachable is retried with
// backoff instead of ending the wait.
func (c *client) waitAnswer(ctx context.Context, id string, limit time.Duration, forever bool) (spec.WaitOutput, error) {
	deadline := time.Now().Add(limit)
	retry, picking := pollRetry{delay: waitRetryInitial}, pollRetry{delay: waitRetryInitial}
	var got pickedUp
	refused, reread := "", false
	for {
		var out spec.WaitOutput
		last, err := c.pollAnswers(ctx, "wait", id, pollWindow{deadline, !forever, retry.deleted}, &out, &out.Status)
		if err != nil {
			if rerr := retry.fail(ctx, c.a, "wait poll", err, deadline, !forever); rerr != nil {
				return out, rerr
			}
			continue
		}
		got.dropUnless(ctx, c, out.Answer)
		if out.Status != spec.QuestionOpen {
			if out.Answer == nil {
				return out, nil
			}
			out.NextStep = media.WithFilesStep(out.NextStep, media.SentBy(out.Answer.From, len(out.Answer.Files))) // an older server doesn't say it
			err := c.deliverAnswer(ctx, &out, &got)
			if away(err) {
				// Not picked up, so the next poll gives the answer again.
				if rerr := picking.fail(ctx, c.a, "picking up the answer", err, deadline, !forever); rerr != nil {
					return out, rerr
				}
				continue
			}
			if !kernel.Is(err, kernel.KindNotFound) {
				return out, err
			}
			// The owner took the answer back before it was picked up. If the
			// server gives it again it was not taken back: it is not for this
			// session, and asking on would never end.
			c.a.removeSaved(got.created)
			got = pickedUp{}
			if out.Answer.ID == refused {
				return out, err
			}
			refused = out.Answer.ID
			// If it corrected an earlier one, that one stands: ask for it once
			// more even at the deadline. Else the question is open again, so
			// keep waiting.
			if out.Answer.Correction && !reread {
				reread = true
				continue
			}
			out = spec.WaitOutput{QuestionID: out.QuestionID, Status: spec.QuestionOpen}
		}
		retry.ok()
		picking.ok()
		if last || !forever && !time.Now().Before(deadline) {
			return out, nil
		}
	}
}

// pickedUp is what a wait has saved of an answer it could not acknowledge
// yet, so that trying again doesn't download it again.
type pickedUp struct {
	id      string
	files   []spec.ResponseFile
	created []spec.ResponseFile
	done    bool // every file is saved, or can't be
}

// restore puts what is saved into ans, the same answer read again.
func (p *pickedUp) restore(ans *spec.Response) {
	if p.id != ans.ID || !slices.EqualFunc(p.files, ans.Files, func(a, b spec.ResponseFile) bool {
		return a.FileRef == b.FileRef
	}) {
		*p = pickedUp{id: ans.ID}
		return
	}
	for i, f := range p.files {
		if p.done || f.Path != "" {
			ans.Files[i] = f
		}
	}
}

// dropUnless removes what is saved of an answer that was taken back: ans, the
// question's answer now, is another one or none.
func (p *pickedUp) dropUnless(ctx context.Context, c *client, ans *spec.Response) {
	if p.id == "" || ans != nil && ans.ID == p.id {
		return
	}
	if c.removeTakenBack(ctx, p.id, p.created) {
		*p = pickedUp{}
	}
}

// save reuses only files this wait saved. A transient error and a file that is
// tooBig leave the reply unacknowledged; a local write error is reported to
// the agent.
func (p *pickedUp) save(ctx context.Context, c *client, ans *spec.Response) error {
	forgetPaths(ans)
	p.restore(ans)
	if p.done {
		return nil
	}
	created, err := c.saveMissingFiles(ctx, ans)
	p.created = append(p.created, created...)
	p.files = ans.Files
	if kernel.Is(err, kernel.KindUnavailable) || isTooBig(err) {
		return err
	}
	if err != nil {
		c.a.warnResponseSave(ans.ID, err)
	}
	p.done = true
	return nil
}

func (c *client) deliverAnswer(ctx context.Context, out *spec.WaitOutput, got *pickedUp) error {
	ans := out.Answer
	if err := got.save(ctx, c, ans); err != nil {
		return err
	}
	c.isReady(ctx, *out)
	return c.call(ctx, "responses-ack", nil, nil, spec.AckInput{ReplyIDs: []string{ans.ID}}, nil)
}

// isReady hands out to c.ready, if there is one.
func (c *client) isReady(ctx context.Context, out any) {
	if c.ready != nil {
		c.ready(ctx, out)
	}
}

func (a *App) sleep(ctx context.Context, d time.Duration) error {
	if a.Sleep != nil {
		return a.Sleep(ctx, d)
	}
	return sleepCtx(ctx, d)
}

func (a *App) warnResponseSave(replyID string, err error) {
	a.tell("cadenza: could not save an answer's files to disk: %v; the answer is printed, but its files were not saved%s\n", err, filesRetry(replyID, ": "))
}

// parseTimeout reads --timeout: a Go duration ("10m", "1h30m"), plain
// seconds, or "none"/empty to wait until answered.
func parseTimeout(v string) (time.Duration, bool, error) {
	switch v {
	case "", "none", "never":
		return 0, true, nil
	}
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		return time.Duration(n) * time.Second, false, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		return 0, false, kernel.Invalid("--timeout %q is not a duration", v).WithFix("use e.g. 30s, 10m or 2h, or leave it out to wait until answered")
	}
	return d, false, nil
}

func (a *App) exit(v any, code int) error {
	if err := a.print(v); err != nil {
		return err
	}
	if code == 0 {
		return nil
	}
	return &exitError{code: code}
}

func filesRetry(id, sep string) string {
	if !hintID(id) {
		return ""
	}
	return sep + "`cadenza files " + id + "` tries again"
}
