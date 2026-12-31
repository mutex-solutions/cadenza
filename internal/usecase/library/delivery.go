package library

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// InboxQuestion holds just what the inbox shows or needs to mark a correction.
type InboxQuestion struct {
	Text           string
	Key            string
	FirstAnswerSeq *int64
}

// Responses lists what the owner sent since the session's last
// acknowledgement. Nothing is marked delivered until Ack.
func (s *Service) Responses(ctx context.Context, a Actor) (ResponsesOutput, error) {
	cursor, hasUpdates, err := s.store.InboxState(ctx, a.viewer())
	if err != nil {
		return ResponsesOutput{}, err
	}
	// A reply is numbered by its event. Stop at the bus's released number: a
	// reply above it may sit beside a lower one that has not committed yet,
	// and acknowledging past that one would mark it delivered unseen.
	upTo := s.pub.Released()
	reps, err := s.store.Undelivered(ctx, a.Owner, a.SessionID, cursor, inboxPage+maxSend)
	if err != nil {
		return ResponsesOutput{}, err
	}
	reps, ids, more := releasedReplies(reps, upTo)
	// A session that can't edit an artifact any more gets nothing from it.
	if reps, _, err = newReader(s.store, a, s.clock.Now()).kept(ctx, reps); err != nil {
		return ResponsesOutput{}, err
	}
	out := ResponsesOutput{Items: make([]Response, 0, len(reps)), Cursor: cursor}
	questions, err := s.store.InboxQuestions(ctx, a.Owner, ids)
	if err != nil {
		return out, err
	}
	files := s.diffFiles(ctx, a.Owner)
	for i := range reps {
		var q *Question
		if id := reps[i].QuestionID; id != "" {
			info, ok := questions[id]
			if !ok {
				return out, kernel.NotFound("question not found")
			}
			reps[i].inbox = &info
			q = &Question{Text: info.Text, Detail: QuestionDetail{Key: info.Key}}
		}
		resp, err := s.toResponse(ctx, a.Owner, &reps[i], q, files)
		if err != nil {
			return out, err
		}
		out.Items = append(out.Items, resp)
		out.Cursor = reps[i].Seq
	}
	if hasUpdates {
		if out.Updates, err = s.updates(ctx, a); err != nil {
			return out, err
		}
	}
	var step string
	if slices.ContainsFunc(reps, func(r Reply) bool { return r.AuthorAgent != "" }) {
		step = nextStep(out.Items, true)
	} else {
		step = NextStep(out.Items)
	}
	step = media.WithFilesStep(withCorrections(withMore(step, out.Items, more), out.Items), sendersOfFiles(out.Items))
	if len(out.Items) == 0 {
		left, err := s.leftUnread(ctx, a)
		if err != nil {
			return out, err
		}
		step = withLeftUnread(step, left)
	}
	out.NextStep = withUpdates(step, out.Updates)
	return out, nil
}

// releasedReplies is the part of reps one inbox read gives, and the questions
// it answers: only replies the bus has released, and no send in part. more says
// that released ones are left for the next read.
func releasedReplies(reps []Reply, upTo int64) (page []Reply, ids []string, more bool) {
	released := len(reps)
	for i := range reps {
		if reps[i].Seq > upTo {
			released = i
			break
		}
	}
	reps = reps[:wholeSends(reps, released)]
	more = released > inboxPage && released > len(reps)
	for i := range reps {
		if id := reps[i].QuestionID; id != "" {
			ids = append(ids, id)
		}
	}
	return reps, ids, more
}

// Ack marks responses up to cursor delivered. Acknowledging an older cursor
// than the current one is a no-op.
func (s *Service) Ack(ctx context.Context, a Actor, cursor int64) error {
	return s.AckReplies(ctx, a, cursor, nil)
}

// maxAckReplies is how many replies one acknowledgement names: all answers of
// a post at once, so that its wait hands over all of them or none.
const maxAckReplies = 2000

// AckReplies marks responses up to cursor delivered, and also the listed
// replies (e.g. the answer `wait` returned, which `responses` would otherwise
// repeat and the apps would show as not yet delivered).
func (s *Service) AckReplies(ctx context.Context, a Actor, cursor int64, replyIDs []string) error {
	if cursor <= 0 && len(replyIDs) == 0 {
		return nil
	}
	if len(replyIDs) > maxAckReplies {
		return kernel.Invalid("acknowledge at most %d replies at once", maxAckReplies)
	}
	return s.ackAll(ctx, a, cursor, replyIDs)
}

// PickUp marks the answers of one wait delivered, however many: all of them,
// or none when it fails.
func (s *Service) PickUp(ctx context.Context, a Actor, replyIDs []string) error {
	return s.ackAll(ctx, a, 0, replyIDs)
}

func (s *Service) ackAll(ctx context.Context, a Actor, cursor int64, replyIDs []string) error {
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		// Its place in the inbox is found through the session only: with the
		// account's lock none is stored once the account and its sessions are gone.
		if err := holdSession(ctx, r, a, true); err != nil {
			return err
		}
		threads, err := markDelivered(ctx, r, a, replyIDs, now)
		if err != nil {
			return err
		}
		// One event per thread, so an app showing that thread sees "has it" at once.
		for _, thread := range threads {
			if _, err := rec.add(ctx, s.event(a, eventlogdomain.EventReplyDelivered, thread, "replies", now)); err != nil {
				return err
			}
		}
		if cursor <= 0 {
			return nil
		}
		cur, err := r.GetCursor(ctx, a.SessionID)
		if err != nil {
			return err
		}
		if cursor <= cur {
			return nil
		}
		unread, err := r.Undelivered(ctx, a.Owner, a.SessionID, 0, 200)
		if err != nil {
			return err
		}
		n, seen, err := deliverUpTo(ctx, r, a, unread, cursor, now)
		if err != nil {
			return err
		}
		if seen > cur {
			if err := r.SetCursor(ctx, a.SessionID, seen); err != nil {
				return err
			}
		}
		if n == 0 {
			return nil
		}
		for _, thread := range threadsUpTo(unread, cursor) {
			if _, err := rec.add(ctx, s.event(a, eventlogdomain.EventReplyDelivered, thread, fmt.Sprint(cursor), now)); err != nil {
				return err
			}
		}
		return nil
	})
}

// deliverUpTo marks the session's replies up to cursor delivered and returns
// how many. Those of an artifact it can't edit any more stay undelivered: it
// never read them. seen is where its inbox goes on: before the first one in a
// deleted artifact, which it gets if the owner undoes the delete.
func deliverUpTo(ctx context.Context, r Repo, a Actor, unread []Reply, cursor int64, now time.Time) (n int, seen int64, err error) {
	if len(unread) == 0 { // as after a pick-up that named every reply
		return 0, cursor, nil
	}
	still := newReader(r, a, now)
	kept, hidden, err := still.kept(ctx, unread)
	if err != nil {
		return 0, 0, err
	}
	if !hidden {
		n, err = r.MarkDelivered(ctx, a.Owner, a.SessionID, cursor, now)
		return n, cursor, err
	}
	seen = cursor
	for i := range unread {
		if still.gone[unread[i].ThreadID] {
			seen = min(seen, unread[i].Seq-1)
		}
	}
	for i := range kept {
		if kept[i].Seq > cursor {
			continue
		}
		ok, err := r.MarkReplyDelivered(ctx, a.Owner, kept[i].ID, now)
		if err != nil {
			return n, seen, err
		}
		if ok {
			n++
		}
	}
	return n, seen, nil
}

// threadsUpTo returns the threads of the replies numbered up to cursor, each
// once: an app showing one of them follows only events that name it.
func threadsUpTo(reps []Reply, cursor int64) []string {
	var threads []string
	for i := range reps {
		if reps[i].Seq <= cursor && !slices.Contains(threads, reps[i].ThreadID) {
			threads = append(threads, reps[i].ThreadID)
		}
	}
	return threads
}

// markDelivered marks the listed replies delivered and returns the threads of
// those that were not already, each once. A reply the owner takes back at the
// same moment is gone: only one of the two changes an undelivered reply (see
// TakeBack).
func markDelivered(ctx context.Context, r Repo, a Actor, replyIDs []string, now time.Time) ([]string, error) {
	var marked []string
	for _, id := range replyIDs {
		// Only replies addressed to this session, or that it may read as
		// history; any other id, existing or not, gets the same answer.
		rep, err := r.GetReply(ctx, a.Owner, id)
		if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return marked, err
		}
		mine := err == nil && rep.SessionID == a.SessionID
		if err == nil && !mine {
			if mine, err = isHistory(ctx, r, a, rep); err != nil {
				return marked, err
			}
		}
		if !mine {
			return marked, kernel.NotFound("reply %s is not for this session", id)
		}
		if rep.DeliveredAt != nil {
			continue
		}
		ok, err := r.MarkReplyDelivered(ctx, a.Owner, id, now)
		if err != nil {
			return marked, err
		}
		if !ok {
			// Delivered by another acknowledgement meanwhile, or taken back.
			if _, err := r.GetReply(ctx, a.Owner, id); err != nil {
				return marked, orTakenBack(err, id)
			}
			continue
		}
		if !slices.Contains(marked, rep.ThreadID) {
			marked = append(marked, rep.ThreadID)
		}
	}
	return marked, nil
}
