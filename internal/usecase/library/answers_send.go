package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Answers sent together. The owner collects answers, comments and a verdict
// and sends them in one call: every item is checked and stored in one
// transaction that holds the artifact, so the send is stored whole or not at
// all, and the agent reads all of it in one inbox. The send's id is kept with
// what it stored: the same send again returns that and stores nothing, also
// after one of its replies was taken back.

// AnswerReceipt is what one send stored, kept under its id.
type AnswerReceipt struct {
	Owner    kernel.OwnerID
	SendID   string
	ThreadID string
	// Fingerprint tells a retry from another send that reuses the id.
	Fingerprint string
	Result      string // a sentResult, as JSON
	CreatedAt   time.Time
}

var sendIDForm = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

// SendAnswers stores everything in the send, or nothing.
func (s *Service) SendAnswers(ctx context.Context, owner kernel.OwnerID, threadID string, in SendAnswersInput) (SendAnswersOutput, error) {
	if err := checkSend(in); err != nil {
		return SendAnswersOutput{}, err
	}
	if err := checkSendItems(in); err != nil {
		return SendAnswersOutput{}, nothingSent(err)
	}
	mark, err := fingerprint(in)
	if err != nil {
		return SendAnswersOutput{}, err
	}
	now := s.clock.Now()
	out := SendAnswersOutput{SendID: in.SendID}
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		w, err := hold(ctx, r, owner, threadID, nil)
		if err != nil {
			return err
		}
		// Read under the artifact's lock: of two calls with one send id, the
		// second finds what the first stored.
		if out.sentResult, out.Replayed, err = sentEarlier(ctx, r, owner, threadID, in.SendID, mark); err != nil || out.Replayed {
			return err
		}
		if out.Replies, err = s.storeSend(ctx, r, rec, w.t, in, now); err != nil {
			return nothingSent(err)
		}
		t, err := r.GetThread(ctx, owner, threadID)
		if err != nil {
			return err
		}
		out.Open = t.OpenQuestions
		result, err := json.Marshal(out.sentResult)
		if err != nil {
			return err
		}
		return r.CreateAnswerReceipt(ctx, &AnswerReceipt{Owner: owner, SendID: in.SendID, ThreadID: threadID,
			Fingerprint: mark, Result: string(result), CreatedAt: now})
	})
	if err != nil {
		return SendAnswersOutput{}, err
	}
	return out, nil
}

// sentEarlier is what an earlier call with this send id stored; found is
// false when there was none. The same id for other content, or in another
// artifact, is a conflict.
func sentEarlier(ctx context.Context, r Repo, owner kernel.OwnerID, threadID, sendID, mark string) (sent sentResult, found bool, err error) {
	rc, err := r.GetAnswerReceipt(ctx, owner, sendID)
	if kernel.Is(err, kernel.KindNotFound) {
		return sent, false, nil
	}
	if err != nil {
		return sent, false, err
	}
	if rc.ThreadID != threadID || rc.Fingerprint != mark {
		return sent, false, kernel.Conflict("this send id was already used for other answers").WithFix("reload and send again")
	}
	if err := json.Unmarshal([]byte(rc.Result), &sent); err != nil {
		return sent, false, kernel.Internal(err, "decode receipt")
	}
	return sent, true, nil
}

// storeSend stores a send's comments, then its answers in the order given,
// then its verdict, so the agent reads them in that order.
func (s *Service) storeSend(ctx context.Context, r Repo, rec *recorder, t *Thread, in SendAnswersInput, now time.Time) ([]SentReply, error) {
	sent := make([]SentReply, 0, len(in.Comments)+len(in.Answers)+1)
	for i, c := range in.Comments {
		p, err := r.GetPost(ctx, t.Owner, c.PostID)
		if err == nil && p.ThreadID != t.ID {
			err = kernel.Invalid("post %s is in another artifact", c.PostID)
		}
		if err == nil {
			err = checkSpot(c.Spot, p)
		}
		if err != nil {
			return nil, ofItem(commentName(i), err)
		}
		rep := &Reply{ID: kernel.NewID("r"), Owner: t.Owner, ThreadID: t.ID, PostID: p.ID, SessionID: t.SessionID,
			Kind: c.Kind, Text: c.Text, Spot: c.Spot, SendID: in.SendID, CreatedAt: now}
		if err := s.saveReply(ctx, r, rec, t, rep, now); err != nil {
			return nil, err
		}
		sent = append(sent, SentReply{ReplyID: rep.ID})
	}
	answers := make([]queued, 0, len(in.Answers)+1)
	for _, a := range in.Answers {
		answers = append(answers, queued{id: a.QuestionID, in: AnswerInput{Choice: a.Choice, Text: a.Text, Decision: a.Decision, Note: a.Note, Skip: a.Skip}})
	}
	if v := in.Review; v != nil {
		answers = append(answers, queued{id: v.QuestionID, review: true,
			in: AnswerInput{Verdict: v.Verdict, Text: v.Text, PostID: v.PostID, Spot: v.Spot}})
	}
	for _, a := range answers {
		rep, err := s.storeQueued(ctx, r, rec, t, a, answering{in: a.in, sendID: in.SendID, now: now})
		if err != nil {
			return nil, ofItem("question "+a.id, err)
		}
		sent = append(sent, SentReply{ReplyID: rep.ID, QuestionID: a.id})
	}
	return sent, nil
}

// queued is one answer of a send; review says it is the send's verdict.
type queued struct {
	id     string
	review bool
	in     AnswerInput
}

// storeQueued answers one question of a send. A review is answered only as
// the send's verdict, and nothing else is: an answer never approves by itself.
func (s *Service) storeQueued(ctx context.Context, r Repo, rec *recorder, t *Thread, a queued, how answering) (*Reply, error) {
	q, err := r.GetQuestion(ctx, t.Owner, a.id)
	if err != nil {
		return nil, err
	}
	switch {
	case q.ThreadID != t.ID:
		return nil, kernel.Invalid("question %s is in another artifact", a.id)
	case q.Review && !a.review:
		return nil, kernel.Invalid("question %s asks for your OK", a.id).WithFix("send it as the review, with a verdict")
	case !q.Review && a.review:
		return nil, kernel.Invalid("question %s is not a review", a.id).WithFix("send it with the answers")
	}
	return s.answerIn(ctx, r, rec, t, q, how)
}

func commentName(i int) string { return fmt.Sprintf("comment %d", i+1) }

// ofItem says which item of a send an error is about, unless the error names
// it. What an item names being gone makes the send wrong: "not found" would
// read as the artifact being gone.
func ofItem(name string, err error) error {
	var ke *kernel.Error
	if !errors.As(err, &ke) {
		return err
	}
	out := *ke
	if out.Kind == kernel.KindNotFound {
		out.Kind = kernel.KindInvalid
	}
	if !strings.Contains(out.Msg, name) {
		out.Msg = name + ": " + out.Msg
	}
	return &out
}

// nothingSent adds to an item's error that the whole send was dropped.
func nothingSent(err error) error {
	var ke *kernel.Error
	if !errors.As(err, &ke) {
		return err
	}
	out := *ke
	out.Msg += "; nothing was sent"
	return &out
}

// checkSendAnswers checks that a send answers each question once, in words
// of a size the store takes.
func checkSendAnswers(in SendAnswersInput) error {
	seen := map[string]bool{}
	if in.Review != nil {
		seen[in.Review.QuestionID] = true
		if err := checkText("text", in.Review.Text, false, MaxReplyText); err != nil {
			return ofItem("question "+in.Review.QuestionID, err)
		}
	}
	for _, a := range in.Answers {
		if a.QuestionID == "" || seen[a.QuestionID] {
			return kernel.Invalid("question %q is answered twice in this send, or has no id", a.QuestionID)
		}
		seen[a.QuestionID] = true
		if err := checkText("text", a.Text, false, MaxReplyText); err != nil {
			return ofItem("question "+a.QuestionID, err)
		}
		if err := checkText("note", a.Note, false, MaxReplyText); err != nil {
			return ofItem("question "+a.QuestionID, err)
		}
	}
	return nil
}

// checkSend checks a send's shape before anything is looked up.
func checkSend(in SendAnswersInput) error {
	switch {
	case !sendIDForm.MatchString(in.SendID):
		return kernel.Invalid("send_id must be 8 to 64 letters, digits, dashes or underscores")
	case len(in.Answers) == 0 && len(in.Comments) == 0 && in.Review == nil:
		return kernel.Invalid("nothing to send").WithFix("send at least one answer, comment or verdict")
	case len(in.Answers) > MaxSendAnswers:
		return kernel.Invalid("at most %d answers in one send, got %d", MaxSendAnswers, len(in.Answers))
	case len(in.Comments) > MaxSendComments:
		return kernel.Invalid("at most %d comments in one send, got %d", MaxSendComments, len(in.Comments))
	}
	return nil
}

// checkSendItems checks each answer and comment before anything is looked up.
func checkSendItems(in SendAnswersInput) error {
	if err := checkSendAnswers(in); err != nil {
		return err
	}
	for i, c := range in.Comments {
		if err := checkSendComment(c); err != nil {
			return ofItem(commentName(i), err)
		}
	}
	return nil
}

func checkSendComment(c QueuedComment) error {
	if c.Kind != librarydomain.ReplyNote && c.Kind != librarydomain.ReplyComment {
		return kernel.Invalid("a send carries notes and comments, not %q", c.Kind)
	}
	if err := checkReplyKind(ReplyInput{PostID: c.PostID, Kind: c.Kind, Text: c.Text, Spot: c.Spot}); err != nil {
		return err
	}
	return checkText("text", c.Text, false, MaxReplyText)
}

// fingerprint is the same for the same send, whatever the order of its JSON
// fields was on the wire.
func fingerprint(in SendAnswersInput) (string, error) {
	b, err := json.Marshal(in)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
