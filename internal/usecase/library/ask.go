package library

import (
	"context"
	"encoding/json"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// maxAskRetryChain bounds how many answered questions an automatic retry id
// may walk through, so a retry can never loop forever.
const maxAskRetryChain = 64

// Ask creates a question and returns at once. An automatic retry
// id (cli-/auto-) replays the earlier question only while it is still open,
// then advances to a new one; an explicit retry id always replays the first
// question so a lost response can be retried safely even after an answer.
func (s *Service) Ask(ctx context.Context, a Actor, in AskInput) (AskOutput, error) {
	if err := checkAsk(in); err != nil {
		return AskOutput{}, err
	}
	prev, retryID, err := s.replayOpenAsk(ctx, a, in.RetryID)
	if err != nil {
		return AskOutput{}, err
	}
	if prev != nil {
		return AskOutput{QuestionID: prev.ID, ThreadID: prev.ThreadID, URL: s.threadURL(prev.ThreadID)}, nil
	}
	in.RetryID = retryID
	out, err := s.askNew(ctx, a, in)
	if kernel.Is(err, kernel.KindConflict) {
		// A concurrent retry with the same retry id won: it took the unique
		// index or closed the question this one replaces. Return its question
		// as a normal replay.
		if existing, gerr := s.store.GetQuestionByRetry(ctx, a.Owner, a.SessionID, in.RetryID); gerr == nil {
			return AskOutput{QuestionID: existing.ID, ThreadID: existing.ThreadID, URL: s.threadURL(existing.ThreadID)}, nil
		}
	}
	return out, err
}

// askNew asks a question no earlier call asked, with its decision version
// when it needs one.
func (s *Service) askNew(ctx context.Context, a Actor, in AskInput) (AskOutput, error) {
	// A standalone question becomes a version of its own: a decision post
	// carrying what, why and what happens on each answer. It
	// goes to the artifact the agent names, else a new one.
	var decision *postPlan
	if in.needsDecision() {
		show, err := decisionPost(in)
		if err != nil {
			return AskOutput{}, err
		}
		posted, err := s.store.GetPostByRetry(ctx, a.Owner, a.SessionID, show.RetryID)
		switch {
		case err == nil:
			in.ThreadID, in.PostID, in.NewThread = posted.ThreadID, posted.ID, false
		case !kernel.Is(err, kernel.KindNotFound):
			return AskOutput{}, err
		default:
			if decision, err = s.planPost(ctx, a, show); err != nil {
				return AskOutput{}, err
			}
			in.ThreadID, in.NewThread = show.ThreadID, show.NewThread
		}
	}
	// A question or post the ask names decides the thread, so then the
	// policy covers every artifact.
	hint := in.ThreadID
	if in.Replaces != "" || in.PostID != "" {
		hint = ""
	}
	var out AskOutput
	err := s.checked(ctx, a, hint, func(g *gate) error {
		return s.tx(ctx, func(r Repo, rec *recorder) error {
			asked, err := s.postDecision(ctx, r, rec, a, g, plannedAsk{in, decision})
			if err != nil {
				return err
			}
			out, err = s.askIn(ctx, r, rec, a, g, asked)
			return err
		})
	})
	return out, err
}

// needsDecision says whether the question gets a decision version: one with
// no post behind it. One that replaces another may do without, and then
// stands beside the version already there; with new reasons it gets its own.
func (in AskInput) needsDecision() bool {
	if in.PostID != "" {
		return false
	}
	reasons := in.Why != "" || in.IfYes != "" || in.IfNo != ""
	return reasons || in.RequireContext && in.Replaces == ""
}

func isAutoAskRetryID(id string) bool {
	return strings.HasPrefix(id, "cli-") || strings.HasPrefix(id, "auto-")
}

// replayOpenAsk resolves base to an existing question or the retry id of
// the question to create. Explicit retry ids replay their question whatever
// its status; automatic ones follow a bounded chain, replaying an open
// question and deriving a fresh retry id after each closed one.
func (s *Service) replayOpenAsk(ctx context.Context, a Actor, base string) (*Question, string, error) {
	if !isAutoAskRetryID(base) {
		prev, err := s.store.GetQuestionByRetry(ctx, a.Owner, a.SessionID, base)
		if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return nil, "", err
		}
		if err == nil {
			return prev, "", nil
		}
		return nil, base, nil
	}
	retryID := base
	for closed := 0; ; closed++ {
		prev, err := s.store.GetQuestionByRetry(ctx, a.Owner, a.SessionID, retryID)
		if kernel.Is(err, kernel.KindNotFound) {
			return nil, retryID, nil
		}
		if err != nil {
			return nil, "", err
		}
		if prev.Open() {
			return prev, "", nil
		}
		if closed >= maxAskRetryChain {
			return nil, "", kernel.Conflict("ask retry id %s has too many earlier questions", base).
				WithFix("pass a new --retry-id or ask without one")
		}
		retryID = nextRetryID(base, prev.ID)
	}
}

// nextRetryID derives the retry id after prev from the original retry id and
// prev's unique id, deterministically and short enough for MaxRetryID.
func nextRetryID(base, prevID string) string {
	return "ask:" + kernel.HashSecret(base + "\x00" + prevID)[:32]
}

func (s *Service) askIn(ctx context.Context, r Repo, rec *recorder, a Actor, g *gate, in AskInput) (AskOutput, error) {
	now := s.clock.Now()
	threadID, replaced, err := s.askTarget(ctx, r, a, g, in)
	if err != nil {
		return AskOutput{}, err
	}
	to := askThread(in, threadID, g)
	if err := holdAsker(ctx, r, a, to.id == ""); err != nil {
		return AskOutput{}, err
	}
	t, created, err := s.resolveThread(ctx, r, a, to)
	if err != nil {
		return AskOutput{}, err
	}
	adopted := false
	if !created {
		adopted = t.Adopt(a)
	}
	if in.Review && in.PostID != "" {
		if err := s.requireAskPost(ctx, r, a.Owner, t, in.PostID); err != nil {
			return AskOutput{}, err
		}
	}
	t.Touch(now)
	if err := s.saveThread(ctx, r, rec, a, t, created); err != nil {
		return AskOutput{}, err
	}
	q, err := s.newQuestion(ctx, r, rec, a, t, questionSpec{postID: in.PostID, text: in.Text, choices: in.Choices,
		waiting: in.Waiting, review: in.Review, notify: in.Notify, retryID: in.RetryID, at: now})
	if err != nil {
		return AskOutput{}, err
	}
	if adopted {
		if err := r.MoveUndelivered(ctx, a.Owner, t.ID, a.SessionID); err != nil {
			return AskOutput{}, err
		}
	}
	if err := s.replace(ctx, r, rec, a, replaced, q); err != nil {
		return AskOutput{}, err
	}
	if q.Review {
		if err := s.closeEarlierReviews(ctx, r, rec, a, t, earlierReviews{replacement: q, now: now}); err != nil {
			return AskOutput{}, err
		}
	}
	return AskOutput{QuestionID: q.ID, ThreadID: t.ID, URL: s.threadURL(t.ID)}, nil
}

// checkAsk checks a question's fields before anything is looked up.
func checkAsk(in AskInput) error {
	if err := checkText("text", in.Text, true, MaxQuestion); err != nil {
		return err
	}
	if err := checkText("retry_id", in.RetryID, true, MaxRetryID); err != nil {
		return err
	}
	if len(in.Choices) > MaxChoices {
		return kernel.Invalid("at most %d choices, got %d", MaxChoices, len(in.Choices))
	}
	if in.Review && len(in.Choices) > 0 {
		return kernel.Invalid("a review is answered with approve or request changes, not choices").
			WithFix("leave out --choice, or leave out --review")
	}
	seen := map[string]bool{}
	for _, c := range in.Choices {
		if err := checkText("choice", c, true, MaxChoice); err != nil {
			return err
		}
		if seen[c] {
			return kernel.Invalid("choice %q is listed twice", c)
		}
		seen[c] = true
	}
	return nil
}

// askTarget is the thread a question goes to, from the question it replaces
// or the post it is about, and the question it replaces. Both must be in a
// thread the agent may continue; anything else is "not found".
func (s *Service) askTarget(ctx context.Context, r Repo, a Actor, g *gate, in AskInput) (string, *Question, error) {
	threadID := in.ThreadID
	var replaced *Question
	if in.Replaces != "" {
		q, err := r.GetQuestion(ctx, a.Owner, in.Replaces)
		if err := s.inThread(ctx, r, a, g, named{what: "question", id: in.Replaces, threadID: q.threadOf(), loadErr: err}); err != nil {
			return "", nil, err
		}
		if threadID == "" {
			threadID = q.ThreadID
		} else if threadID != q.ThreadID {
			return "", nil, kernel.Invalid("question %s is in another artifact", in.Replaces)
		}
		replaced = q
	}
	if in.PostID != "" {
		post, err := r.GetPost(ctx, a.Owner, in.PostID)
		if err := s.inThread(ctx, r, a, g, named{what: "post", id: in.PostID, threadID: post.threadOf(), loadErr: err}); err != nil {
			return "", nil, err
		}
		if threadID == "" {
			threadID = post.ThreadID
		} else if threadID != post.ThreadID {
			return "", nil, kernel.Invalid("post %s is in another artifact", in.PostID)
		}
	}
	return threadID, replaced, nil
}

// named is a question, reply or post an agent named, as loading it went.
type named struct {
	what, id string
	threadID string
	loadErr  error
	// holderOnly refuses every session but the one that holds the thread:
	// only that one gets the answer.
	holderOnly bool
}

// inThread checks that what the agent named is in a thread it may continue.
func (s *Service) inThread(ctx context.Context, r Repo, a Actor, g *gate, n named) error {
	if n.loadErr != nil && !kernel.Is(n.loadErr, kernel.KindNotFound) {
		return n.loadErr
	}
	var t *Thread
	if n.loadErr == nil {
		var err error
		if t, err = getThread(ctx, r, a, n.threadID); err != nil {
			return err
		}
	}
	if err := within(g, a, t, n.what, n.id); err != nil {
		return waitElsewhere(g, t, n, err)
	}
	if n.holderOnly && !t.owns(a) {
		return askedElsewhere(t, n)
	}
	return nil
}

// waitElsewhere words the refusal for waiting on a question the session can
// read but another session asked: starting a new artifact, the fix for a
// post, gets no answer.
func waitElsewhere(g *gate, t *Thread, n named, err error) error {
	if !n.holderOnly || t == nil || !kernel.Is(err, kernel.KindForbidden) || !g.loaded() || decide(g.policy, t) != permissiondomain.Read {
		return err
	}
	return askedElsewhere(t, n)
}

// askedElsewhere refuses waiting on another session's question.
func askedElsewhere(t *Thread, n named) error {
	return kernel.Forbidden("%s %s was asked by another agent session; only that session gets its answer", n.what, n.id).
		WithFix("ask your own question with `cadenza ask`; run `cadenza open %s` to read what was asked", t.ID)
}

// replace marks old as replaced by q. It reads old again, now that the thread
// is locked: the owner may have answered it since.
func (s *Service) replace(ctx context.Context, r Repo, rec *recorder, a Actor, old, q *Question) error {
	now := q.CreatedAt
	if old == nil {
		return nil
	}
	old, err := r.GetQuestion(ctx, a.Owner, old.ID)
	if err != nil {
		return err
	}
	if err := old.ReplaceWith(q.ID, now); err != nil {
		return err
	}
	if err := r.CloseQuestion(ctx, old); err != nil {
		return err
	}
	_, err = rec.add(ctx, s.event(a, eventlogdomain.EventQuestionChanged, q.ThreadID, old.ID, now))
	return err
}

// questionSpec is what a new question says.
type questionSpec struct {
	postID, text    string
	choices         []string
	waiting, review bool
	notify, retryID string
	at              time.Time
}

func (s *Service) newQuestion(ctx context.Context, r Repo, rec *recorder, a Actor, t *Thread, in questionSpec) (*Question, error) {
	q := &Question{ID: kernel.NewID("q"), Owner: a.Owner, ThreadID: t.ID, PostID: in.postID, SessionID: a.SessionID,
		Text: in.text, TextHTML: s.render.Render(in.text), Choices: in.choices, Waiting: in.waiting, NotifyTitle: in.notify,
		Status: librarydomain.QuestionOpen, RetryID: in.retryID, Review: in.review, CreatedAt: in.at}
	if err := r.CreateQuestion(ctx, q); err != nil {
		return nil, err
	}
	if _, err := rec.add(ctx, s.event(a, eventlogdomain.EventQuestionAsked, t.ID, q.ID, in.at)); err != nil {
		return nil, err
	}
	return q, nil
}

// QuestionState is what `cadenza wait` reports. It does not block; the HTTP
// layer waits for events and calls it again. Handing over an answer does not
// pick it up: the agent acknowledges it (responses-ack) once its files are
// saved, and an answer the owner took back meanwhile is then "not found".
func (s *Service) QuestionState(ctx context.Context, a Actor, questionID string) (WaitOutput, *Question, error) {
	q, err := s.store.GetQuestion(ctx, a.Owner, questionID)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return WaitOutput{}, nil, err
	}
	rep, aerr := s.currentAnswer(ctx, q)
	if aerr != nil {
		return WaitOutput{}, nil, aerr
	}
	// An answer for this session is its own to read, as in its inbox.
	mine := rep != nil && rep.SessionID == a.SessionID
	if !mine {
		n := named{what: "question", id: questionID, threadID: q.threadOf(), loadErr: err, holderOnly: true}
		if err := s.checked(ctx, a, q.threadOf(), func(g *gate) error {
			return s.inThread(ctx, s.store, a, g, n)
		}); err != nil {
			return WaitOutput{}, nil, s.askedInDeleted(ctx, a, q, err)
		}
		if rep, err = s.answerAsHistory(ctx, rep); err != nil {
			return WaitOutput{}, nil, err
		}
	}
	out := WaitOutput{QuestionID: q.ID, Status: q.Status, ReplacedBy: q.ReplacedBy}
	if q.Status != librarydomain.QuestionAnswered {
		return out, q, nil
	}
	if rep == nil {
		// Taken back between the two reads: the question is open again.
		out.Status = librarydomain.QuestionOpen
		return out, q, nil
	}
	resp, err := s.toResponse(ctx, a.Owner, rep, q)
	if err != nil {
		return out, q, err
	}
	// Only a session that got the first answer has something to redo.
	resp.Correction = resp.Correction && mine
	out.Answer = &resp
	return out, q, nil
}

// plannedAsk is a question and the decision version it gets, if any.
type plannedAsk struct {
	in       AskInput
	decision *postPlan
}

// postDecision posts the decision version planned for the question, if
// any, in the question's own transaction: an ask that is refused, because the
// owner answered the question it replaces, leaves no version behind. It
// returns the question as asked about that version.
func (s *Service) postDecision(ctx context.Context, r Repo, rec *recorder, a Actor, g *gate, ask plannedAsk) (AskInput, error) {
	in := ask.in
	if ask.decision == nil {
		return in, nil
	}
	threadID, _, err := s.askTarget(ctx, r, a, g, in)
	if err != nil {
		return in, err
	}
	pl := *ask.decision
	pl.target.id, pl.target.gate = threadID, g
	// The question comes next in this transaction, and its machine is locked
	// before the artifact.
	if err := holdAsker(ctx, r, a, threadID == ""); err != nil {
		return in, err
	}
	posted, err := s.postIn(ctx, r, rec, a, pl)
	if err != nil {
		return in, err
	}
	in.ThreadID, in.PostID, in.NewThread = posted.ThreadID, posted.PostID, false
	return in, nil
}

// decisionPost is a standalone question's decision version.
func decisionPost(in AskInput) (ShowInput, error) {
	if in.Replaces != "" && in.NewThread {
		return ShowInput{}, kernel.Invalid("a question that replaces another stays in its artifact").WithFix("leave out --new, or leave out --replaces")
	}
	if strings.TrimSpace(in.Why) == "" {
		return ShowInput{}, kernel.Invalid("a question on its own needs its context: why you ask").
			WithFix(`add --why "<the reason and facts that matter>" (and --if-yes/--if-no: what you do on each answer), or ask --about <post id> for a question about work you posted`)
	}
	if (in.Review || len(in.Choices) == 0) && (strings.TrimSpace(in.IfYes) == "" || strings.TrimSpace(in.IfNo) == "") {
		if in.Review {
			return ShowInput{}, kernel.Invalid("a review on its own needs what happens on each answer").
				WithFix(`add --if-yes "<what you do when approved>" and --if-no "<what you do when changes are asked>"`)
		}
		return ShowInput{}, kernel.Invalid("a question without choices is read as yes/no, and needs what happens on each answer").
			WithFix(`add --if-yes "<what you do on yes>" and --if-no "<what you do on no>", ` +
				`or --choice "<answer>" for each answer you expect (your human can add their own words)`)
	}
	data := map[string]string{"what": firstLine(in.Text, 500), "why": in.Why}
	if in.IfYes != "" {
		data["if_yes"] = in.IfYes
	}
	if in.IfNo != "" {
		data["if_no"] = in.IfNo
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return ShowInput{}, err
	}
	title := in.Title
	if title == "" {
		title = firstLine(in.Text, MaxTitle)
	}
	threadID := in.ThreadID
	if threadID == LatestThread {
		threadID = ""
	}
	return ShowInput{ThreadID: threadID, NewThread: threadID == "" && in.Replaces == "", Title: title, Notify: in.Notify, replaces: in.Replaces,
		RetryID: "decision:" + in.RetryID, Attachments: []AttachmentInput{{Template: DecisionTemplate, Data: raw}}}, nil
}

// askThread is where a question goes: the artifact it names, else (from
// inside the server, with no context) the session's latest, else a new one
// titled by the question.
func askThread(in AskInput, threadID string, g *gate) target {
	title := in.Title
	if title == "" {
		title = firstLine(in.Text, MaxTitle)
	}
	return target{id: threadID, forceNew: in.NewThread, title: title, gate: g, anyLatest: !in.RequireContext && in.Why == ""}
}

// askedInDeleted is err, or for the session's own question in an artifact the
// owner deleted what happened to it: "not found" alone reads as a wrong id.
// It doesn't say to ask again: the same words would find the same question.
func (s *Service) askedInDeleted(ctx context.Context, a Actor, q *Question, err error) error {
	if q == nil || q.SessionID != a.SessionID || !kernel.Is(err, kernel.KindNotFound) {
		return err
	}
	deleted, derr := s.store.WasDeleted(ctx, a.Owner, q.ThreadID)
	if derr != nil || !deleted {
		return err
	}
	return kernel.NotFound("the owner deleted the artifact question %s is in, so no answer will come", q.ID).
		WithFix("go on without the answer; if the owner brings the artifact back within %d days, you can wait for it again", DeleteGraceDays)
}
