package notify

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// PostCooldown limits notifications about new posts to one per thread in
// this window, so an agent posting progress does not buzz the phone each time.
// Questions and "finished" always notify.
const PostCooldown = 2 * time.Minute

// Handle decides whether an event needs the owner and, if so, notifies once:
// an event handled before (delivered twice, or replayed) notifies nothing.
// A request's notification opens the artifact with the request and never
// approves it; a repeat request merges into the first and a muted
// agent's is refused, so neither makes an event.
func (s *Service) Handle(ctx context.Context, e eventlogdomain.Event) error {
	if !s.notifies(e) {
		return nil
	}
	n, ok, err := s.compose(ctx, e)
	if kernel.Is(err, kernel.KindNotFound) {
		// Deleted, or closed to them since: nothing to say, and no failure.
		return nil
	}
	if err != nil || !ok {
		return err
	}
	set, err := s.settings(ctx, e.Owner)
	if err != nil || !set.Wants(n.kind) || n.unless != "" && set.Wants(n.unless) {
		return err
	}
	first, err := s.repo.ClaimEvent(ctx, e.Owner, n.claimSequence(e), s.clock.Now())
	if err != nil || !first {
		return err
	}
	msg := n.messageOf(e, set.Shows)
	msg.due = s.due(e)
	// A new sign-in may be someone else: it is never held back.
	if set.QuietAt(s.clock.Now()) && n.kind != notifydomain.KindDevice {
		return s.hold(ctx, e.Owner, msg)
	}
	_, err = s.sendAll(ctx, e.Owner, msg)
	return err
}

// messageOf is the note's message, with what e refers to.
func (n note) messageOf(e eventlogdomain.Event, shows string) Message {
	msg := n.message(shows)
	msg.activity = activityKind(n.info.Did)
	if e.Kind == eventlogdomain.EventQuestionAsked {
		msg.question = e.RefID
	}
	if n.settles(e.Kind) {
		msg.about = notifydomain.About{Kind: e.Kind, RefID: e.RefID, SessionID: e.SessionID}
	}
	if n.kind == notifydomain.KindRequest && e.RefID != "" {
		msg.Data = map[string]string{"request": e.RefID}
	}
	return msg
}

// settles reports whether what the note tells of can be over before the summary
// after quiet hours: answered, taken back, blocked or restored.
func (n note) settles(event string) bool {
	switch event {
	case eventlogdomain.EventAccessRequested, eventlogdomain.EventPublishRequested, eventlogdomain.EventCopyShared, eventlogdomain.EventCopyTakenDown:
		return true
	}
	return n.info.Mention == mentionAsked
}

func (n note) claimSequence(e eventlogdomain.Event) int64 {
	if n.came && n.info.ByLink {
		// Claim one notification per person, artifact and UTC day, even
		// across restarts. Real event numbers are positive. The events
		// themselves still reach every app and the trace keeps every visit.
		key := sha256.Sum256([]byte(e.ThreadID + "\x00" + e.RefID + "\x00" + e.At.UTC().Format(time.DateOnly)))
		return -1 - int64(binary.BigEndian.Uint64(key[:])>>1)
	}
	return e.Seq
}

// Skip old events before starting workers during catch-up, and check again
// on delivery in case the event waited in a busy account's queue.
func (s *Service) notifies(e eventlogdomain.Event) bool {
	if !e.At.IsZero() && s.clock.Now().Sub(e.At) > time.Hour {
		return false
	}
	switch e.Kind {
	case eventlogdomain.EventQuestionAsked, eventlogdomain.EventPostAdded, eventlogdomain.EventThreadReady,
		eventlogdomain.EventAccessRequested, eventlogdomain.EventPublishRequested, eventlogdomain.EventCopyPublished,
		eventlogdomain.EventCopyShared, eventlogdomain.EventCopyTakenDown, eventlogdomain.EventDeviceSignedIn,
		eventlogdomain.EventSharingChanged, eventlogdomain.EventReplyAdded, eventlogdomain.EventArtifactPublished:
		return true
	case eventlogdomain.EventSharedChanged:
		return e.ThreadID != "" // an artifact itself; a copy has events of its own
	}
	return false
}

// compose describes the event as a note; false when it shouldn't notify
// (a post within the cooldown).
func (s *Service) compose(ctx context.Context, e eventlogdomain.Event) (note, bool, error) {
	if e.Kind == eventlogdomain.EventDeviceSignedIn {
		return note{kind: notifydomain.KindDevice}, true, nil
	}
	info, err := s.describe.Describe(ctx, e)
	if err != nil {
		return note{}, false, err
	}
	if info.ViewOnly {
		// A question asks nothing of somebody who can't answer it.
		if e.Kind == eventlogdomain.EventQuestionAsked {
			return note{}, false, nil
		}
		info.Asks = info.OnlyAsks
	}
	switch e.Kind {
	case eventlogdomain.EventReplyAdded, eventlogdomain.EventArtifactPublished:
		return s.byPerson(ctx, e, info)
	case eventlogdomain.EventSharedChanged:
		return note{kind: notifydomain.KindShared, info: info}, true, nil
	case eventlogdomain.EventSharingChanged:
		return note{kind: notifydomain.KindShared, info: info, came: true}, true, nil
	case eventlogdomain.EventAccessRequested, eventlogdomain.EventPublishRequested:
		return requestNote(e.Kind, info), true, nil
	case eventlogdomain.EventQuestionAsked:
		return questionNote(info), true, nil
	case eventlogdomain.EventThreadReady:
		return note{kind: notifydomain.KindReview, info: info, says: saysReady}, info.ThreadStatus == librarydomain.ThreadReady, nil
	case eventlogdomain.EventCopyPublished:
		return publishNote(info), true, nil
	case eventlogdomain.EventCopyShared:
		return note{kind: notifydomain.KindShared, info: info}, true, nil
	case eventlogdomain.EventCopyTakenDown:
		return note{kind: notifydomain.KindTakedown, info: info}, true, nil
	}
	return s.posted(ctx, e, info)
}

// posted is the note of a new version; false when its question notifies for
// it, or it comes too soon after the last.
func (s *Service) posted(ctx context.Context, e eventlogdomain.Event, info library.EventInfo) (note, bool, error) {
	posted := note{kind: notifydomain.KindReview, info: info, says: saysPosted}
	if info.Asks {
		// One post never buzzes twice: its question notifies for it. A post
		// that is only a question says nothing itself, so the question's
		// switch alone decides; one that also shows work still notifies as
		// work when questions are off.
		asked := questionNote(info).kind
		if info.OnlyAsks || asked == posted.kind {
			return note{}, false, nil
		}
		posted.unless = asked
	}
	quiet, err := s.cooling(ctx, e, info, PostCooldown)
	if err != nil || !quiet {
		return posted, !quiet, err
	}
	// A person's answer starts a new round for them alone. Use event
	// order, not timestamps: the answer and revision can share a millisecond.
	answered, err := s.repo.AnsweredSincePost(ctx, e.Owner, e.ThreadID, e.Seq)
	return posted, answered, err
}

// cooling reports whether an event comes less than pause after the thread's last
// notification. A thread's first post always notifies. An event may be handled
// long after its turn, when the server ended in between or the account's queue is
// behind: the pause goes from when that notification was due to when this event
// was, however late either is told. So what was held back stays silent, and what
// came after the pause is told.
func (s *Service) cooling(ctx context.Context, e eventlogdomain.Event, info library.EventInfo, pause time.Duration) (bool, error) {
	if info.FirstPost {
		return false, nil
	}
	kind := activityKind(info.Did)
	last, err := s.repo.LastDueForThread(ctx, e.Owner, e.ThreadID, kind)
	if err != nil {
		return false, err
	}
	return !last.IsZero() && s.due(e).Sub(last) < pause, nil
}

// due is when a running server handles e, or now when that is still to come or
// e doesn't say when it was.
func (s *Service) due(e eventlogdomain.Event) time.Time {
	now, at := s.clock.Now(), e.At
	if e.Kind == eventlogdomain.EventPostAdded {
		at = at.Add(library.PostGrace)
	}
	if e.At.IsZero() || at.After(now) {
		return now
	}
	return at
}
