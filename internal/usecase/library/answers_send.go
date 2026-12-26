package library

import (
	"bytes"
	"cmp"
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
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// Answers sent together. The owner collects answers, comments and a verdict
// and sends them in one call: every item is checked and stored in one
// transaction that holds the artifact, so the send is stored whole or not at
// all, and the agent reads all of it in one inbox. The send's id is kept with
// what it stored: the same send again returns that and stores nothing, also
// after one of its replies was taken back.

// AnswerReceipt is what one send stored, kept under its id.
type AnswerReceipt struct {
	Owner kernel.OwnerID
	// Author is the invited person who sent it, "" for the owner: two
	// people's sends never meet, whatever their ids.
	Author   kernel.OwnerID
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
	return s.SendAnswersAs(ctx, own(owner, threadID), in)
}

// SendAnswersAs is SendAnswers for who may edit the artifact.
func (s *Service) SendAnswersAs(ctx context.Context, x Reach, in SendAnswersInput) (SendAnswersOutput, error) {
	owner, threadID := x.owner, x.id
	mark, err := checkedMark(in)
	if err != nil {
		return SendAnswersOutput{}, err
	}
	// A send that came before needs none of its files, which may be gone.
	refs, of := sendFiles(in)
	if _, before, err := sentEarlier(ctx, s.store, x, threadID, sendMark{in.SendID, mark}); err != nil {
		return SendAnswersOutput{}, err
	} else if before {
		refs = nil
	}
	out := SendAnswersOutput{SendID: in.SendID}
	err = s.txWithFiles(ctx, x, refs, func(r Repo, rec *recorder, record files.RecordFiles) error {
		to, err := sendSessions(ctx, r, owner, in)
		if err != nil {
			return nothingSent(err)
		}
		w, err := holdFor(ctx, r, x, holding{id: threadID, sessions: to})
		if err != nil {
			return err
		}
		// Read under the artifact's lock: of two calls with one send
		// id, the second finds what the first stored.
		if out.sentResult, out.Replayed, err = sentEarlier(ctx, r, x, threadID, sendMark{in.SendID, mark}); err != nil || out.Replayed {
			return err
		}
		if err := record(ctx, r); err != nil {
			return err
		}
		now := s.clock.Now()
		var added bool
		if out.Replies, added, err = s.storeSend(ctx, r, rec, w, in, now); err != nil {
			return nothingSent(err)
		}
		if added {
			if err := w.wrote(ctx, r, now); err != nil {
				return err
			}
		}
		t, err := r.GetThread(ctx, owner, threadID)
		if err != nil {
			return err
		}
		out.Open = t.OpenQuestions
		return keepReceipt(ctx, r, AnswerReceipt{Owner: owner, Author: x.author(), SendID: in.SendID, ThreadID: threadID,
			Fingerprint: mark, CreatedAt: now}, out.sentResult)
	})
	var refused *files.RefusedFile
	if errors.As(err, &refused) {
		return SendAnswersOutput{}, nothingSent(ofItem(of[refused.At], refused.Err))
	}
	if err != nil {
		return SendAnswersOutput{}, err
	}
	return out, s.nameRecipients(ctx, x, out.Replies)
}

// checkedMark checks a send as it came, and returns its fingerprint.
func checkedMark(in SendAnswersInput) (string, error) {
	if err := checkSend(in); err != nil {
		return "", err
	}
	if err := checkSendItems(in); err != nil {
		return "", nothingSent(err)
	}
	return fingerprint(in)
}

// keepReceipt keeps what a send stored under the send's id.
func keepReceipt(ctx context.Context, r Repo, rc AnswerReceipt, sent sentResult) error {
	result, err := json.Marshal(sent)
	if err != nil {
		return err
	}
	rc.Result = string(result)
	return r.CreateAnswerReceipt(ctx, &rc)
}

// nameRecipients names the agent session each reply of a send went to.
func (s *Service) nameRecipients(ctx context.Context, x Reach, sent []SentReply) error {
	who := s.refs(x.owner)
	for i := range sent {
		ref, err := who.of(ctx, sent[i].SessionID)
		if err != nil {
			return err
		}
		sent[i].To = ref
		if !x.Owned() {
			sent[i].To = agentOnly(ref)
		}
	}
	return nil
}

// sendSessions are the sessions the items of a send may go to, read before
// the locks: for each the one the owner names, else the one that asked or
// made the version. An item that names nothing known is refused later, by
// its name.
func sendSessions(ctx context.Context, r Repo, owner kernel.OwnerID, in SendAnswersInput) ([]string, error) {
	seen := map[string]bool{}
	var ids []string
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, c := range in.Comments {
		p, err := r.GetPost(ctx, owner, c.PostID)
		if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return nil, err
		}
		if err == nil {
			add(cmp.Or(c.SessionID, p.SessionID))
		}
	}
	asked := make([]QueuedAnswer, 0, len(in.Answers)+1)
	asked = append(asked, in.Answers...)
	if v := in.Review; v != nil {
		asked = append(asked, QueuedAnswer{QuestionID: v.QuestionID, SessionID: v.SessionID})
	}
	for _, a := range asked {
		q, err := r.GetQuestion(ctx, owner, a.QuestionID)
		if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return nil, err
		}
		if err == nil {
			add(cmp.Or(a.SessionID, q.SessionID))
		}
	}
	return ids, nil
}

// sendMark is a send's id, and the fingerprint of what is sent.
type sendMark struct{ id, mark string }

// sentEarlier is what an earlier call of x with this send id stored; found is
// false when there was none. The same id for other content, or in another
// artifact, is a conflict.
func sentEarlier(ctx context.Context, r Repo, x Reach, threadID string, in sendMark) (sent sentResult, found bool, err error) {
	rc, err := r.GetAnswerReceipt(ctx, x.owner, x.author(), in.id)
	if kernel.Is(err, kernel.KindNotFound) {
		return sent, false, nil
	}
	if err != nil {
		return sent, false, err
	}
	if rc.ThreadID != threadID || rc.Fingerprint != in.mark {
		return sent, false, kernel.Conflict("this send id was already used for something else").WithFix("reload and send again")
	}
	if err := json.Unmarshal([]byte(rc.Result), &sent); err != nil {
		return sent, false, kernel.Internal(err, "decode receipt")
	}
	return sent, true, nil
}

// storeSend stores a send's comments, then its answers in the order given,
// then its verdict, so an agent reads its own in that order. Each item goes
// to the session that asked or made the version (recipient); one that can't
// get it any more refuses the whole send. added is false when all of it was
// stored before, by another send.
func (s *Service) storeSend(ctx context.Context, r Repo, rec *recorder, w held, in SendAnswersInput, now time.Time) (sent []SentReply, added bool, err error) {
	sent = make([]SentReply, 0, len(in.Comments)+len(in.Answers)+1)
	for i, c := range in.Comments {
		one, before, err := s.storeCommentOnce(ctx, r, rec, w, c, sending{id: in.SendID, now: now})
		if err != nil {
			return nil, false, ofItem(commentName(i), err)
		}
		sent, added = append(sent, one), added || !before
	}
	answers := make([]queued, 0, len(in.Answers)+1)
	for _, a := range in.Answers {
		answers = append(answers, queued{id: a.QuestionID, in: AnswerInput{Choice: a.Choice, Text: a.Text, Decision: a.Decision, Note: a.Note, Skip: a.Skip, SessionID: a.SessionID, Files: a.Files}})
	}
	if v := in.Review; v != nil {
		answers = append(answers, queued{id: v.QuestionID, review: true,
			in: AnswerInput{Verdict: v.Verdict, Text: v.Text, PostID: v.PostID, Spot: v.Spot, SessionID: v.SessionID, Files: v.Files}})
	}
	for _, a := range answers {
		rep, err := s.storeQueued(ctx, r, rec, w, a, answering{in: a.in, sendID: in.SendID, now: now})
		if err != nil {
			return nil, false, ofItem("question "+a.id, err)
		}
		sent, added = append(sent, SentReply{ReplyID: rep.ID, QuestionID: a.id, SessionID: rep.SessionID}), true
	}
	return sent, added, nil
}

// sending is the send an item belongs to, and when it came.
type sending struct {
	id  string
	now time.Time
}

// storeCommentOnce stores a comment of a send, unless one with its id and
// content is stored already: two tabs show one queue, so both may send it.
// before says that it was. Read under the artifact's lock, as the send's own
// receipt is.
func (s *Service) storeCommentOnce(ctx context.Context, r Repo, rec *recorder, w held, c QueuedComment, in sending) (one SentReply, before bool, err error) {
	if c.SendID == "" { // from an older app
		one, err = s.storeComment(ctx, r, rec, w, c, in)
		return one, false, err
	}
	// Other words under the same id are another comment: it was changed after it went.
	mark, err := fingerprint(c)
	if err != nil {
		return SentReply{}, false, err
	}
	rc := AnswerReceipt{Owner: w.t.Owner, Author: w.by.author(), SendID: "comment:" + mark, ThreadID: w.t.ID, Fingerprint: mark, CreatedAt: in.now}
	was, found, err := sentEarlier(ctx, r, w.by, rc.ThreadID, sendMark{rc.SendID, mark})
	if err != nil {
		return SentReply{}, false, err
	}
	if found {
		return was.Replies[0], true, nil
	}
	one, err = s.storeComment(ctx, r, rec, w, c, in)
	if err != nil {
		return SentReply{}, false, err
	}
	return one, false, keepReceipt(ctx, r, rc, sentResult{Replies: []SentReply{one}})
}

func (s *Service) storeComment(ctx context.Context, r Repo, rec *recorder, w held, c QueuedComment, in sending) (SentReply, error) {
	t := w.t
	p, err := r.GetPost(ctx, t.Owner, c.PostID)
	if err != nil {
		return SentReply{}, err
	}
	if p.ThreadID != t.ID {
		return SentReply{}, kernel.Invalid("post %s is in another artifact", c.PostID)
	}
	if err := checkSpot(c.Spot, p); err != nil {
		return SentReply{}, err
	}
	to, err := recipient(ctx, r, t, in.now, p.SessionID, c.SessionID)
	if err != nil {
		return SentReply{}, err
	}
	rep := &Reply{ID: kernel.NewID("r"), Owner: t.Owner, ThreadID: t.ID, PostID: p.ID, SessionID: to,
		Kind: c.Kind, Text: c.Text, Spot: c.Spot, Files: c.Files, SendID: in.id, CreatedAt: in.now, Author: w.by.author()}
	if err := s.saveReply(ctx, r, rec, w, rep, in.now); err != nil {
		return SentReply{}, err
	}
	return SentReply{ReplyID: rep.ID, SessionID: to}, nil
}

// queued is one answer of a send; review says it is the send's verdict.
type queued struct {
	id     string
	review bool
	in     AnswerInput
}

// storeQueued answers one question of a send. A review is answered only as
// the send's verdict, and nothing else is: an answer never approves by itself.
func (s *Service) storeQueued(ctx context.Context, r Repo, rec *recorder, w held, a queued, how answering) (*Reply, error) {
	t := w.t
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
	return s.answerIn(ctx, r, rec, w, q, how)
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
		return badSendID()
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
	return eachFiles(in, func(item string, files []media.FileRef) error {
		if err := checkReplyFiles(files); err != nil {
			return ofItem(item, err)
		}
		return nil
	})
}

// eachFiles calls fn with the name and the files of every item of a send.
func eachFiles(in SendAnswersInput, fn func(item string, files []media.FileRef) error) error {
	for i, c := range in.Comments {
		if err := fn(commentName(i), c.Files); err != nil {
			return err
		}
	}
	for _, a := range in.Answers {
		if err := fn("question "+a.QuestionID, a.Files); err != nil {
			return err
		}
	}
	if in.Review != nil {
		return fn("question "+in.Review.QuestionID, in.Review.Files)
	}
	return nil
}

// sendFiles are the files of a send with their previews, and beside each the
// name of the item it belongs to.
func sendFiles(in SendAnswersInput) (refs []media.FileRef, of []string) {
	_ = eachFiles(in, func(item string, files []media.FileRef) error {
		for _, f := range withPreviews(files) {
			refs, of = append(refs, f), append(of, item)
		}
		return nil
	})
	return refs, of
}

func checkSendComment(c QueuedComment) error {
	if c.Kind != librarydomain.ReplyNote && c.Kind != librarydomain.ReplyComment {
		return kernel.Invalid("a send carries notes and comments, not %q", c.Kind)
	}
	if c.SendID != "" && !sendIDForm.MatchString(c.SendID) {
		return badSendID()
	}
	if err := checkReplyKind(ReplyInput{PostID: c.PostID, Kind: c.Kind, Text: c.Text, Spot: c.Spot, Files: c.Files}); err != nil {
		return err
	}
	return checkText("text", c.Text, false, MaxReplyText)
}

func badSendID() error {
	return kernel.Invalid("send_id must be 8 to 64 letters, digits, dashes or underscores")
}

// replyMark is the fingerprint of a reply sent with an id, "" for one without:
// an app older than the id sends none.
func replyMark(in ReplyInput) (string, error) {
	if in.SendID == "" {
		return "", nil
	}
	if !sendIDForm.MatchString(in.SendID) {
		return "", badSendID()
	}
	if len(in.Extra) > 0 {
		// Raw JSON keeps the order it came in; a map is written sorted.
		d := json.NewDecoder(bytes.NewReader(in.Extra))
		d.UseNumber()
		var extra any
		if err := d.Decode(&extra); err != nil {
			return "", kernel.Invalid("extra is not JSON: %v", err)
		}
		sorted, err := json.Marshal(extra)
		if err != nil {
			return "", err
		}
		in.Extra = sorted
	}
	return fingerprint(in)
}

// fingerprint is the same for the same send, whatever the order of its JSON
// fields was on the wire.
func fingerprint(in any) (string, error) {
	b, err := json.Marshal(in)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
