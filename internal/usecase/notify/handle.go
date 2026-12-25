package notify

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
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
	if !notifies(e.Kind) {
		return nil
	}
	n, ok, err := s.compose(ctx, e)
	if err != nil || !ok {
		return err
	}
	set, err := s.settings(ctx, e.Owner)
	if err != nil || !set.Wants(n.kind) || n.unless != "" && set.Wants(n.unless) {
		return err
	}
	first, err := s.repo.ClaimEvent(ctx, e.Owner, e.Seq, s.clock.Now())
	if err != nil || !first {
		return err
	}
	msg := n.message(set.PrivateTitles)
	if n.kind == notifydomain.KindRequest && e.RefID != "" {
		msg.Data = map[string]string{"request": e.RefID}
	}
	// A new sign-in may be someone else: it is never held back.
	if set.QuietAt(s.clock.Now()) && n.kind != notifydomain.KindDevice {
		return s.hold(ctx, e.Owner, msg)
	}
	_, err = s.sendAll(ctx, e.Owner, msg)
	return err
}

func notifies(kind string) bool {
	switch kind {
	case eventlogdomain.EventQuestionAsked, eventlogdomain.EventPostAdded, eventlogdomain.EventThreadReady,
		eventlogdomain.EventAccessRequested, eventlogdomain.EventPublishRequested, eventlogdomain.EventCopyPublished,
		eventlogdomain.EventCopyShared, eventlogdomain.EventCopyTakenDown, eventlogdomain.EventDeviceSignedIn:
		return true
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
	switch e.Kind {
	case eventlogdomain.EventAccessRequested, eventlogdomain.EventPublishRequested:
		return note{kind: notifydomain.KindRequest, info: info, phrase: phraseRequest, body: bodyRequest}, true, nil
	case eventlogdomain.EventQuestionAsked:
		return questionNote(info), true, nil
	case eventlogdomain.EventThreadReady:
		return note{kind: notifydomain.KindReview, info: info, phrase: phraseReady, body: bodyReady}, true, nil
	case eventlogdomain.EventCopyPublished:
		n := note{kind: notifydomain.KindPublish, info: info, phrase: phrasePublish, body: bodyPublish}
		if info.Synced {
			n.phrase, n.body = phraseSynced, bodySynced
		}
		return n, true, nil
	case eventlogdomain.EventCopyShared:
		return note{kind: notifydomain.KindShared, info: info}, true, nil
	case eventlogdomain.EventCopyTakenDown:
		return note{kind: notifydomain.KindTakedown, info: info}, true, nil
	}
	posted := note{kind: notifydomain.KindReview, info: info, phrase: phrasePosted, body: bodyPosted}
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
	quiet, err := s.cooling(ctx, e, info)
	return posted, !quiet, err
}

// cooling reports whether a post comes too soon after the thread's last
// notification. A thread's first post always notifies.
func (s *Service) cooling(ctx context.Context, e eventlogdomain.Event, info library.EventInfo) (bool, error) {
	if info.FirstPost {
		return false, nil
	}
	last, err := s.repo.LastSentForThread(ctx, e.Owner, e.ThreadID)
	if err != nil {
		return false, err
	}
	return !last.IsZero() && s.clock.Now().Sub(last) < PostCooldown, nil
}
