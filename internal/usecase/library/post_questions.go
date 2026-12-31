package library

import (
	"context"
	"errors"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
)

// Questions sent with a post. They are made in the post's transaction, in the
// order given, and the owner gets one notification for all of them: only the
// first one's event is recorded, and none when the post also asks for review,
// whose own event then speaks for the post.

var questionKey = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// checkPostQuestions checks every question sent with a post. asks says the
// post's template already asks a question of its own.
func checkPostQuestions(qs []PostQuestion, asks bool) error {
	if len(qs) == 0 {
		return nil
	}
	if asks {
		return kernel.Invalid("this post's template already asks a question, so it can't carry questions").
			WithFix("post the template without --ask, or use another template")
	}
	if len(qs) > MaxPostQuestions {
		return kernel.Invalid("a post asks at most %d questions, got %d", MaxPostQuestions, len(qs)).
			WithFix("ask about fewer things, or post the rest with the next version")
	}
	keys := map[string]bool{}
	for i, q := range qs {
		if err := checkQuestionParts(q); err != nil {
			return numbered(i, err)
		}
		if q.Key != "" && keys[q.Key] {
			return numbered(i, kernel.Invalid("key %q is used twice", q.Key).WithFix("give each question its own key"))
		}
		keys[q.Key] = true
	}
	return nil
}

// roomToAsk refuses n more questions of the session when it would then have
// more than MaxOpenQuestions waiting; freed are open ones this call closes.
// The caller holds the session's machine, so two calls can't both take the
// last place.
func roomToAsk(ctx context.Context, r Repo, a Actor, n, freed int) error {
	if n == 0 {
		return nil
	}
	open, err := r.CountOpenQuestions(ctx, a.Owner, a.SessionID)
	if err != nil {
		return err
	}
	if open-freed+n > MaxOpenQuestions {
		return kernel.Invalid("this session has %d questions waiting for your human; the limit is %d", open, MaxOpenQuestions).
			WithFix("wait for answers, or take back questions you no longer need with `cadenza withdraw`")
	}
	return nil
}

// numbered says which question of a post an error is about.
func numbered(i int, err error) error {
	var ke *kernel.Error
	if !errors.As(err, &ke) {
		return err
	}
	out := *ke
	out.Msg = fmt.Sprintf("question %d: %s", i+1, ke.Msg)
	return &out
}

// checkQuestionParts checks one question's text, choices and what it says
// besides them, for a question sent with a post or asked later.
func checkQuestionParts(q PostQuestion) error {
	if err := checkText("text", q.Text, true, MaxQuestion); err != nil {
		return err
	}
	if err := checkChoices(q.Choices); err != nil {
		return err
	}
	for _, f := range []struct {
		name, v string
		limit   int
	}{{"reason", q.Reason, MaxReason}, {"group", q.Group, MaxGroup}, {"proposal", q.Proposal, MaxQuestion}, {"at", q.At, MaxPlace}} {
		if err := checkText(f.name, f.v, false, f.limit); err != nil {
			return err
		}
	}
	// The apps show these two beside their own words, so they are one clean line.
	for name, v := range map[string]string{"reason": q.Reason, "group": q.Group} {
		if !kernel.OneCleanLine(v) {
			return kernel.Invalid("%s must be one line of plain text", name).
				WithFix("leave out line breaks, tabs and characters that change the direction of the text")
		}
	}
	if q.Key != "" && !questionKey.MatchString(q.Key) {
		return kernel.Invalid("key %q is not a valid key", q.Key).
			WithFix("use 1 to %d letters, digits, dots, dashes or underscores", MaxKey)
	}
	return checkAdvice(q)
}

// checkAdvice checks a recommendation or proposal against the choices.
func checkAdvice(q PostQuestion) error {
	switch {
	case q.Proposal != "" && (len(q.Choices) > 0 || q.Recommend != ""):
		return kernel.Invalid("a proposal is approved, changed or rejected, so it takes no choices").
			WithFix("leave out the choices and recommend, or leave out the proposal")
	case q.Recommend != "" && len(q.Choices) == 0:
		return kernel.Invalid("recommend needs choices").WithFix("add the choices, the recommended one among them")
	case q.Recommend != "" && !slices.Contains(q.Choices, q.Recommend):
		return kernel.Invalid("recommend %q is not one of its choices", q.Recommend).
			WithFix("use exactly one of: %s", quoted(q.Choices))
	case q.Reason != "" && q.Recommend == "" && q.Proposal == "":
		return kernel.Invalid("a reason needs recommend or proposal").WithFix("add what you recommend or propose, or leave out the reason")
	}
	return nil
}

// checkChoices checks a question's choices: how many, how long, none twice.
func checkChoices(choices []string) error {
	if len(choices) > MaxChoices {
		return kernel.Invalid("at most %d choices, got %d", MaxChoices, len(choices))
	}
	seen := map[string]bool{}
	for _, c := range choices {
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

func quoted(list []string) string {
	out := make([]string, len(list))
	for i, x := range list {
		out[i] = fmt.Sprintf("%q", x)
	}
	return strings.Join(out, ", ")
}

// detailOf is what a question says besides its text, with its place found
// among atts, and the HTML the apps show. The returned text HTML also holds
// the proposal and the recommendation, for apps that don't know them.
func (s *Service) detailOf(q PostQuestion, atts []Attachment) (QuestionDetail, string) {
	return s.detailWith(q, renderAsked(s.render, q.Text), atts)
}

// detailWith is detailOf for a question whose text is rendered already.
func (s *Service) detailWith(q PostQuestion, ask string, atts []Attachment) (QuestionDetail, string) {
	d := QuestionDetail{Key: q.Key, Group: q.Group, At: q.At, Recommend: q.Recommend, Reason: q.Reason, Proposal: q.Proposal}
	if p, ok := findPlace(q.At, atts); ok {
		d.Placed, d.Attachment, d.Page, d.Block = true, p.Attachment, p.Page, p.Block
	}
	return withAdvice(s.render, d, ask)
}

// withAdvice sets the detail's HTML from its text; the HTML returned is the
// question with its proposal and recommendation.
func withAdvice(r Renderer, d QuestionDetail, ask string) (QuestionDetail, string) {
	d.AskHTML, d.ProposalHTML = "", ""
	if d.Proposal == "" && d.Recommend == "" {
		return d, ask
	}
	d.AskHTML = ask
	full := ask
	if d.Proposal != "" {
		d.ProposalHTML = renderAsked(r, d.Proposal)
		full += d.ProposalHTML
	}
	if line := adviceLine(d); line != "" {
		full += "<p>" + html.EscapeString(line) + "</p>"
	}
	return d, full
}

// renderAsked renders a question's words. They name nobody, and the apps' lists
// make a space of every tag, so an @ stays with its word.
func renderAsked(r Renderer, md string) string { return mention.Together(r.Render(md)) }

// askHTML is the question's text as HTML; its reasons are rendered each on
// their own, so a code block left open in one doesn't swallow the next.
func askHTML(r Renderer, text string, reasonsAt [3]int) string {
	out := ""
	for _, piece := range splitReasons(text, reasonsAt) {
		out += renderAsked(r, piece)
	}
	return out
}

// RenderQuestion makes a stored question's HTML again from its text and its
// detail, as asking it did: the reasons under it on their own (askHTML), then
// the proposal and the recommendation.
func RenderQuestion(r Renderer, text string, d QuestionDetail) (QuestionDetail, string) {
	return withAdvice(r, d, askHTML(r, text, d.ReasonsAt))
}

// adviceLine is the recommendation and its reason in plain words.
func adviceLine(d QuestionDetail) string {
	if d.Recommend == "" {
		return d.Reason
	}
	line := "Recommended: " + d.Recommend
	if d.Reason != "" {
		line += " · " + d.Reason
	}
	return line
}

// postQuestions asks what a post asks, in the post's transaction: its
// template's question or review, then the questions sent with it. It returns
// the first, if any, and the others.
func (s *Service) postQuestions(ctx context.Context, r Repo, rec *recorder, a Actor, t *Thread, pl postPlan) (*Question, []*Question, error) {
	now, post := pl.post.CreatedAt, pl.post
	// Another agent than the one that made the artifact posts by a grant, and so asks by it.
	byGrant := post.ByGrant
	n := len(pl.in.Questions)
	if pl.question != nil {
		n++
	}
	if err := roomToAsk(ctx, r, a, n, 0); err != nil {
		return nil, nil, err
	}
	var asked *Question
	if pl.question != nil {
		text := pl.question.Text
		if pl.question.NameVersion {
			var err error
			if text, err = reviewText(ctx, r, pl.in.Title, post); err != nil {
				return nil, nil, err
			}
		}
		q, err := s.newQuestion(ctx, r, rec, a, t, questionSpec{postID: post.ID, text: text, choices: pl.question.Choices,
			waiting: true, review: pl.question.Review, byGrant: byGrant, notify: pl.in.Notify, retryID: "post:" + pl.in.RetryID,
			at: now})
		if err != nil {
			return nil, nil, err
		}
		asked = q
	}
	sent := make([]*Question, 0, len(pl.in.Questions))
	for i, in := range pl.in.Questions {
		detail, textHTML := s.detailOf(in, post.Attachments)
		q, err := s.newQuestion(ctx, r, rec, a, t, questionSpec{postID: post.ID, text: in.Text, textHTML: textHTML, choices: in.Choices,
			notify: pl.in.Notify, retryID: setRetryID(pl.in.RetryID, i+1), at: now, ordinal: i + 1, detail: detail,
			quiet: asked != nil || i > 0, byGrant: byGrant})
		if err != nil {
			return nil, nil, err
		}
		sent = append(sent, q)
	}
	return asked, sent, nil
}

// setRetryID is the retry id of question n of the post with this retry id,
// short enough for MaxRetryID whatever the post's is.
func setRetryID(postRetryID string, n int) string {
	return fmt.Sprintf("postq:%s:%d", kernel.HashSecret(postRetryID)[:32], n)
}
