package library

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// What an agent is told about its questions when it posts or asks. It is
// read from what is stored, so a retry after a lost answer says the same.

// undrawn says in one warning which diagrams and charts of p can't be drawn,
// and what to do.
func undrawn(p *Post) []string {
	var said strings.Builder
	for _, a := range p.Attachments {
		for _, w := range template.Undrawn(a.View) {
			said.WriteString(w)
			if !strings.HasSuffix(w, "?") {
				said.WriteString(".")
			}
			said.WriteString(" ")
		}
	}
	if said.Len() == 0 {
		return nil
	}
	return []string{said.String() + "Your human may not see it drawn: correct it and post a new version to artifact " + p.ThreadID}
}

// maxNamedQuestions is how many ids a warning lists.
const maxNamedQuestions = 10

// asked adds to out the questions sent with post p by session a, and what
// the agent should know about them: parts that don't exist, and questions
// still open on earlier versions.
func (s *Service) asked(ctx context.Context, r Repo, a Actor, p *Post, out *ShowOutput) error {
	qs, err := r.ListQuestions(ctx, a.Owner, p.ThreadID)
	if err != nil {
		return err
	}
	var missing []string
	var elsewhere []Question
	for i := range qs {
		q := &qs[i]
		switch {
		case q.PostID == p.ID && q.Ordinal > 0 && q.SessionID == a.SessionID:
			out.QuestionIDs = append(out.QuestionIDs, q.ID)
			if q.Detail.unplaced() {
				missing = append(missing, fmt.Sprintf("question %d: no part %q; it shows at the top", q.Ordinal, q.Detail.At))
			}
		case q.Open() && !q.Review && q.PostID != p.ID:
			elsewhere = append(elsewhere, *q)
		}
	}
	if len(missing) > 0 {
		out.Warnings = append(out.Warnings, strings.Join(missing, "; ")+". "+partsHint(p.Attachments))
	}
	if len(elsewhere) == 0 {
		return nil
	}
	posts, err := r.ListPosts(ctx, a.Owner, p.ThreadID)
	if err != nil {
		return err
	}
	out.Warnings = append(out.Warnings, stillWaiting(a, p, posts, elsewhere)...)
	return nil
}

// nobodyAsked warns that post p shows a decision without a question to answer:
// it reads like one, but only a question reaches the owner as one.
func nobodyAsked(p *Post, out *ShowOutput) {
	if out.QuestionID != "" || len(out.QuestionIDs) > 0 ||
		!slices.ContainsFunc(p.Attachments, func(a Attachment) bool { return a.Template == DecisionTemplate }) {
		return
	}
	out.Warnings = append(out.Warnings, fmt.Sprintf("nobody was asked: the decision template only shows a decision. "+
		"To get an answer, run `cadenza ask \"…\" --about %s`; next time run only `cadenza ask`, which posts the decision too", p.ID))
}

// posted is a post stored in this transaction: its artifact as it was before
// the post, and the questions the post brought.
type posted struct {
	t    *Thread
	p    *Post
	sent []*Question
}

// askedNow is asked for a post stored in this transaction: sent are the
// questions it brought, and t says whether the artifact had open questions
// before it. So a post to an artifact where nothing waits reads nothing, and
// any other reads only what still waits on earlier versions.
func (s *Service) askedNow(ctx context.Context, r Repo, a Actor, in posted, out *ShowOutput) error {
	t, p := in.t, in.p
	var missing []string
	for _, q := range in.sent {
		out.QuestionIDs = append(out.QuestionIDs, q.ID)
		if q.Detail.unplaced() {
			missing = append(missing, fmt.Sprintf("question %d: no part %q; it shows at the top", q.Ordinal, q.Detail.At))
		}
	}
	if len(missing) > 0 {
		out.Warnings = append(out.Warnings, strings.Join(missing, "; ")+". "+partsHint(p.Attachments))
	}
	if t.OpenQuestions == 0 {
		return nil
	}
	earlier, err := r.OpenQuestionsBefore(ctx, a.Owner, t.ID, p.Seq)
	if err != nil {
		return err
	}
	out.Warnings = append(out.Warnings, waitingOnEarlier(a, earlier)...)
	return nil
}

// stillWaiting tells the session about the questions among qs on versions
// before p: its own, which it can take back, and another session's, which it
// can't.
func stillWaiting(a Actor, p *Post, posts []Post, qs []Question) []string {
	before := map[string]bool{}
	for i := range posts {
		before[posts[i].ID] = posts[i].Seq < p.Seq
	}
	var earlier []Question
	for i := range qs {
		if before[qs[i].PostID] {
			earlier = append(earlier, qs[i])
		}
	}
	return waitingOnEarlier(a, earlier)
}

// waitingOnEarlier words stillWaiting for the questions on earlier versions.
func waitingOnEarlier(a Actor, qs []Question) []string {
	var mine []string
	others := 0
	for i := range qs {
		if qs[i].SessionID == a.SessionID {
			mine = append(mine, qs[i].ID)
		} else {
			others++
		}
	}
	var out []string
	if n := len(mine); n > 0 {
		more := ""
		if n > maxNamedQuestions {
			mine, more = mine[:maxNamedQuestions], fmt.Sprintf(" and %d more", n-maxNamedQuestions)
		}
		out = append(out, fmt.Sprintf("%s on earlier versions still wait and stay there; take back the ones you no longer need with `cadenza withdraw <id>`: %s%s",
			count(n, "open question"), strings.Join(mine, ", "), more))
	}
	if others > 0 {
		out = append(out, fmt.Sprintf("%s another session asked on earlier versions still wait for your human; you can't take them back", count(others, "open question")))
	}
	return out
}

// unplaced: the agent named a part its post doesn't have.
func (d QuestionDetail) unplaced() bool { return d.At != "" && !d.Placed }

// askDetail is what a question asked on its own says besides its text, with
// a warning when the part it names is not in its post.
func (s *Service) askDetail(ctx context.Context, r Repo, a Actor, in AskInput) (QuestionDetail, string, []string, error) {
	var atts []Attachment
	if in.At != "" {
		p, err := r.GetPost(ctx, a.Owner, in.PostID)
		if err != nil {
			return QuestionDetail{}, "", nil, err
		}
		atts = p.Attachments
	}
	d, textHTML := s.detailWith(in.parts(), askHTML(s.render, in.Text, in.reasonsAt), atts)
	d.ReasonsAt = in.reasonsAt
	return d, textHTML, placeWarning(d, atts), nil
}

func placeWarning(d QuestionDetail, atts []Attachment) []string {
	if !d.unplaced() {
		return nil
	}
	return []string{fmt.Sprintf("no part %q; the question shows at the top. %s", d.At, partsHint(atts))}
}

// askedBefore is what the call that asked q returned, for a retry.
func (s *Service) askedBefore(ctx context.Context, q *Question) (AskOutput, error) {
	out := AskOutput{QuestionID: q.ID, ThreadID: q.ThreadID, URL: s.threadURL(q.ThreadID)}
	if !q.Detail.unplaced() {
		return out, nil
	}
	p, err := s.store.GetPost(ctx, q.Owner, q.PostID)
	if kernel.Is(err, kernel.KindNotFound) {
		return out, nil
	}
	if err != nil {
		return AskOutput{}, err
	}
	out.Warnings = placeWarning(q.Detail, p.Attachments)
	return out, nil
}

// keyIsFree refuses a key that another question of the session on the same
// post has, or its answers couldn't be told apart. A question taken back or
// replaced leaves its key to the next one. The caller holds the artifact.
func keyIsFree(ctx context.Context, r Repo, a Actor, in AskInput) error {
	if in.Key == "" || in.PostID == "" {
		return nil
	}
	qs, err := r.ListPostQuestions(ctx, a.Owner, in.PostID)
	if err != nil {
		return err
	}
	gone := []string{librarydomain.QuestionWithdrawn, librarydomain.QuestionReplaced}
	for i := range qs {
		q := &qs[i]
		if q.Detail.Key != in.Key || q.SessionID != a.SessionID || q.ID == in.Replaces || slices.Contains(gone, q.Status) {
			continue
		}
		if q.RetryID == in.RetryID {
			// The same ask got here first: the caller returns its question.
			return kernel.Conflict("question %s was just asked", q.ID)
		}
		return kernel.Invalid("key %q is used by question %s on this post", in.Key, q.ID).WithFix("give each question its own key")
	}
	return nil
}
