package library

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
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
	in = in.withReasons()
	if err := checkAsk(in); err != nil {
		return AskOutput{}, err
	}
	prev, retryID, err := s.replayOpenAsk(ctx, a, in.RetryID)
	if err != nil {
		return AskOutput{}, err
	}
	if prev != nil {
		if err := s.nowWaiting(ctx, a, in, prev); err != nil {
			return AskOutput{}, err
		}
		return s.askedBefore(ctx, prev)
	}
	in.RetryID = retryID
	out, err := s.askNew(ctx, a, in)
	if kernel.Is(err, kernel.KindConflict) || kernel.Is(err, kernel.KindForbidden) {
		// A concurrent retry with the same retry id won: it took the unique
		// index or the account's last place, or closed the question this one replaces. Return its question
		// as a normal replay.
		if existing, gerr := s.store.GetQuestionByRetry(ctx, a.Owner, a.SessionID, in.RetryID); gerr == nil {
			return s.askedBefore(ctx, existing)
		}
	}
	return out, err
}

// nowWaiting marks the open question prev when the agent that asked it says
// now that it is blocked: the retry id leaves that out, so it isn't asked twice.
func (s *Service) nowWaiting(ctx context.Context, a Actor, in AskInput, prev *Question) error {
	if !in.Waiting || prev.Waiting || !prev.Open() {
		return nil
	}
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if _, err := r.GetThreadForUpdate(ctx, a.Owner, prev.ThreadID); err != nil {
			return err
		}
		q, err := r.GetQuestion(ctx, a.Owner, prev.ID)
		if err != nil || !q.Open() || q.Waiting {
			return err
		}
		q.Waiting = true
		if err := r.UpdateQuestion(ctx, q); err != nil {
			return err
		}
		_, err = rec.add(ctx, s.event(a, eventlogdomain.EventQuestionChanged, q.ThreadID, q.ID, s.clock.Now()))
		return err
	})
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
			if err := checkShow(show); err != nil {
				return AskOutput{}, err
			}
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
			out, err = s.askIn(ctx, r, rec, a, asked)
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

// withReasons puts why the agent asks and what it does on each answer under a
// question about a post, which gets no decision version to show them. Each is
// rendered on its own, so a code block left open in one doesn't swallow the next.
func (in AskInput) withReasons() AskInput {
	if in.PostID == "" || strings.TrimSpace(in.Text) == "" {
		return in
	}
	for i, text := range []string{in.Why, in.IfYes, in.IfNo} {
		if text := strings.TrimSpace(text); text != "" {
			in.Text += "\n\n"
			in.reasonsAt[i] = len(in.Text)
			in.Text += reasonLabel(i) + text
		}
	}
	return in
}

// reasonLabels name the reasons under a question, in their order.
var reasonLabels = [...]string{"Why", "If yes", "If no"}

func reasonLabel(i int) string { return "**" + reasonLabels[i] + ":** " }

// splitReasons takes a question's text apart as withReasons put it together:
// the question, then each reason. Starts that don't fit the text, as an export
// may hold, leave it whole.
func splitReasons(text string, reasonsAt [3]int) []string {
	var pieces []string
	start := 0
	for i, at := range reasonsAt {
		if at == 0 {
			continue
		}
		if at < start+3 || at > len(text) || text[at-2:at] != "\n\n" || !strings.HasPrefix(text[at:], reasonLabel(i)) {
			return []string{text}
		}
		pieces = append(pieces, text[start:at-2])
		start = at
	}
	return append(pieces, text[start:])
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

func (s *Service) askIn(ctx context.Context, r Repo, rec *recorder, a Actor, ask placedAsk) (AskOutput, error) {
	now := s.clock.Now()
	in, at, replaced := ask.in, ask.at, ask.replaced
	t := at.t
	if err := onlyVersions(at.hand, t, "a question"); err != nil {
		return AskOutput{}, err
	}
	if in.Review && in.PostID != "" {
		if err := s.requireAskPost(ctx, r, a.Owner, t, in.PostID); err != nil {
			return AskOutput{}, err
		}
	}
	if err := keyIsFree(ctx, r, a, in); err != nil {
		return AskOutput{}, err
	}
	if !ask.posted {
		t.Touch(now)
		if err := s.saveThread(ctx, r, rec, a, t, at.created); err != nil {
			return AskOutput{}, err
		}
	}
	spec := questionSpec{postID: in.PostID, text: in.Text, choices: in.Choices,
		waiting: in.Waiting, review: in.Review, byGrant: at.hand == handEdit, notify: in.Notify, retryID: in.RetryID, at: now}
	var warnings []string
	var err error
	if spec.detail, spec.textHTML, warnings, err = s.askDetail(ctx, r, a, in); err != nil {
		return AskOutput{}, err
	}
	freed := 0
	if replaced != nil {
		freed = 1
	}
	if err := roomToAsk(ctx, r, a, 1, freed); err != nil {
		return AskOutput{}, err
	}
	q, err := s.newQuestion(ctx, r, rec, a, t, spec)
	if err != nil {
		return AskOutput{}, err
	}
	if err := s.afterAsk(ctx, r, rec, a, t, asked{q: q, replaced: replaced, at: at, now: now}); err != nil {
		return AskOutput{}, err
	}
	return AskOutput{QuestionID: q.ID, ThreadID: t.ID, URL: s.threadURL(t.ID), Warnings: warnings}, nil
}

// asked is a question just stored and what it changes around it.
type asked struct {
	q        *Question
	replaced *Question
	at       placed
	now      time.Time
}

// afterAsk closes what the new question replaces.
func (s *Service) afterAsk(ctx context.Context, r Repo, rec *recorder, a Actor, t *Thread, k asked) error {
	if err := s.replace(ctx, r, rec, a, k.replaced, k.q); err != nil {
		return err
	}
	if k.q.Review {
		return s.closeEarlierReviews(ctx, r, rec, a, t, earlierReviews{replacement: k.q, now: k.now})
	}
	return nil
}

// checkAsk checks a question's fields before anything is looked up.
func checkAsk(in AskInput) error {
	if err := checkQuestionParts(in.parts()); err != nil {
		return err
	}
	if err := checkText("retry_id", in.RetryID, true, MaxRetryID); err != nil {
		return err
	}
	extras := in.At != "" || in.Recommend != "" || in.Proposal != ""
	switch {
	case in.Review && len(in.Choices) > 0:
		return kernel.Invalid("a review is answered with approve or request changes, not choices").
			WithFix("leave out --choice, or leave out --review")
	case in.Review && extras:
		return kernel.Invalid("a review takes no place, recommendation or proposal").WithFix("leave them out, or leave out --review")
	case in.At != "" && in.PostID == "":
		return kernel.Invalid("a place needs the post the question is about").WithFix("add --about <post id>, or leave out --at")
	}
	return nil
}

// parts is what the question says, as for one sent with a post.
func (in AskInput) parts() PostQuestion {
	return PostQuestion{Key: in.Key, Group: in.Group, Text: in.Text, Choices: in.Choices, Recommend: in.Recommend,
		Reason: in.Reason, Proposal: in.Proposal, At: in.At}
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
		if strings.HasPrefix(in.PostID, "t_") {
			return "", nil, kernel.Invalid("%s is an artifact; a question is about one version of it", in.PostID).
				WithFix("pass the version's id (p_…), which `cadenza post` gave you")
		}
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
	// holderOnly refuses a session that only the owner lets edit the thread:
	// another session's question is not its to wait for.
	holderOnly bool
	// asker: the session asked the question itself, in an artifact the owner
	// lets it edit: it waits for its own answer without holding the artifact.
	asker bool
	// action is what the agent does with it, refused on the owner's canvas,
	// which takes versions only; "" when that is checked elsewhere.
	action string
	// lock keeps the thread as it is read here until the transaction ends:
	// for a change that would otherwise land in a thread just deleted.
	lock bool
}

// inThread checks that what the agent named is in a thread it may continue.
func (s *Service) inThread(ctx context.Context, r Repo, a Actor, g *gate, n named) error {
	if n.loadErr != nil && !kernel.Is(n.loadErr, kernel.KindNotFound) {
		return n.loadErr
	}
	var t *Thread
	if n.loadErr == nil {
		read := getThread
		if n.lock {
			read = getThreadForUpdate
		}
		var err error
		if t, err = read(ctx, r, a, n.threadID); err != nil {
			return err
		}
	}
	if err := within(g, a, t, n.what, n.id); err != nil {
		return waitElsewhere(g, t, n, err)
	}
	if n.action != "" {
		if err := onlyVersions(handEdit, t, n.action); err != nil {
			return err
		}
	}
	if n.holderOnly && !t.owns(a) && !n.asker {
		return askedElsewhere(t, n)
	}
	return nil
}

// waitElsewhere words the refusal for waiting on a question the session can
// read but another session asked: starting a new artifact, the fix for a
// post, gets no answer.
func waitElsewhere(g *gate, t *Thread, n named, err error) error {
	if !n.holderOnly || n.asker || t == nil || !kernel.Is(err, kernel.KindForbidden) || !g.loaded() || decide(g.policy, t) != permissiondomain.Read {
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

// decisionPost is a standalone question's decision version.
func decisionPost(in AskInput) (ShowInput, error) {
	if in.Replaces != "" && in.NewThread {
		return ShowInput{}, kernel.Invalid("a question that replaces another stays in its artifact").WithFix("leave out --new, or leave out --replaces")
	}
	if strings.TrimSpace(in.Why) == "" {
		return ShowInput{}, kernel.Invalid("a question on its own needs its context: why you ask").
			WithFix("%s", missingContext(in))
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

// missingContext says everything a question without its context needs, so that
// one more call is enough.
func missingContext(in AskInput) string {
	fix := `add --why "<the reason and facts that matter>"`
	if noOutcome := strings.TrimSpace(in.IfYes) == "" || strings.TrimSpace(in.IfNo) == ""; noOutcome {
		outcome := `--if-yes "<what you do on yes>" and --if-no "<what you do on no>"`
		switch {
		case in.Review:
			fix += ", and " + outcome
		case len(in.Choices) == 0:
			fix += `, and --choice "<answer>" for each answer you expect (or, for a yes/no question, ` + outcome + ")"
		}
	}
	return fix + "; or ask --about <post id> for a question about work you posted"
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
