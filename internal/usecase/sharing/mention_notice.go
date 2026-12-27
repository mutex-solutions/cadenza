package sharing

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const (
	mentionAskRef    = "mention-ask:"
	mentionSharedRef = "mention-shared:"
)

// MentionNotice resolves a private sharing event for the owner. Never send
// a late question after a decision, a change of name or a block.
func (s *Service) MentionNotice(ctx context.Context, owner kernel.OwnerID, id, ref string) (Mention, bool, error) {
	person, ask := strings.CutPrefix(ref, mentionAskRef)
	if !ask {
		var ok bool
		person, ok = strings.CutPrefix(ref, mentionSharedRef)
		if !ok {
			return Mention{}, false, nil
		}
	}
	rows, err := s.d.Store.ListMentions(ctx, owner, id)
	if err != nil {
		return Mention{}, true, err
	}
	for _, m := range rows {
		if string(m.Person) != person || ask && m.State != mentionAsked || !ask && m.State != mentionShared {
			continue
		}
		ok, err := s.currentMention(ctx, s.d.Store, &mentionWork{m: m})
		if err != nil {
			return Mention{}, true, err
		}
		if ok {
			return m, true, nil
		}
		break
	}
	return Mention{}, true, missingShare()
}

func (m Mention) byOwner() bool {
	return m.By.Kind == librarydomain.ActorPerson && m.By.ID == string(m.Owner)
}

func (s *Service) currentMention(ctx context.Context, r Repo, w *mentionWork) (bool, error) {
	ok, err := s.mentionAllowed(ctx, r, w)
	if err != nil || !ok {
		return false, err
	}
	m := w.m
	now := s.d.Clock.Now()
	had, err := personOn(ctx, r, m.ArtifactID, m.Person, now)
	if err != nil {
		return false, err
	}
	if m.State == mentionAsked {
		w.previous = had // an explicit re-invite still respects an earlier decline
		return had.State == "" || m.PromptSeq != 0 && had.State == librarydomain.ShareRemoved, nil
	}
	return had.open(now) || had.State == librarydomain.ShareIn, nil
}
