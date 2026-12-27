package notify

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Only storage distinguishes comments and note saves for their separate
// cooldowns. The relay and delivery log use the shared kind.
const (
	writingKind = "writing"
	commentKind = "comment"
)

func activityKind(did string) string {
	switch did {
	case librarydomain.TraceVersion:
		return writingKind
	case librarydomain.TraceCommented:
		return commentKind
	}
	return ""
}

// writingCooldown is how long the owner hears nothing more of somebody writing
// in a note: it saves itself all the time.
const writingCooldown = time.Hour

// personDid is what an invited person did, after their name: with the
// artifact's title and with private titles on.
var personDid = map[string][2]string{
	librarydomain.TraceApproved:  {"approved “%s”", "approved something you shared"},
	librarydomain.TraceChanges:   {"asked for changes in “%s”", "asked for changes in something you shared"},
	librarydomain.TraceAnswered:  {"answered a question in “%s”", "answered a question in something you shared"},
	librarydomain.TraceSkipped:   {"skipped a question in “%s”", "skipped a question in something you shared"},
	librarydomain.TraceCommented: {"commented on “%s”", "commented on something you shared"},
	librarydomain.TraceVersion:   {"wrote in “%s”", "wrote in something you shared"},
	librarydomain.TracePutBack:   {"put an earlier version of “%s” back", "put back an earlier version of something you shared"},
}

// byPerson is the note about what an invited person did in the owner's
// artifact; false for anything the owner did, for somebody who isn't the
// owner, and for a comment or a save of a note soon after the last notification.
func (s *Service) byPerson(ctx context.Context, e eventlogdomain.Event, info library.EventInfo) (note, bool, error) {
	if info.Did == "" || info.Owner != "" {
		return note{}, false, nil
	}
	n := note{kind: notifydomain.KindShared, info: info}
	var pause time.Duration
	switch info.Did {
	case librarydomain.TraceCommented:
		pause = PostCooldown
	case librarydomain.TraceVersion:
		pause = writingCooldown
	default:
		return n, true, nil
	}
	quiet, err := s.cooling(ctx, e, info, pause)
	return n, !quiet, err
}
