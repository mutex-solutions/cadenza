package sharing

import (
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// MentionSettings lists only people the owner explicitly allowed.
type MentionSettings struct {
	Level   string
	Allowed []MentionPermission
}

// MentionPermission is one person the owner's agents may invite by a mention.
// Who blocked the owner has the handle and the name from then.
type MentionPermission struct{ ID, Handle, Name string }

// MentionSettings reads what the owner's mentions may do and for whom.
func (s *Service) MentionSettings(ctx context.Context, owner kernel.OwnerID) (MentionSettings, error) {
	return s.d.Store.MentionSettings(ctx, owner)
}

// ForgetMentionPermission leaves existing invitations and memberships alone.
func (s *Service) ForgetMentionPermission(ctx context.Context, owner kernel.OwnerID, person string) error {
	// Like a missing permission, a non-account is a no-op. Don't take a
	// writer lock for it. A server's first owner can predate account ids.
	if !kernel.HasPrefix(person, "o") && kernel.OwnerID(person) != accessdomain.SingletonOwnerID {
		return nil
	}
	return s.d.Store.InTx(ctx, func(r Repo) error {
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		return r.ForgetMentionPermission(ctx, owner, kernel.OwnerID(person))
	})
}

// SetMentionLevel never changes existing shares or pending questions.
func (s *Service) SetMentionLevel(ctx context.Context, owner kernel.OwnerID, level string) error {
	switch level {
	case "off", librarydomain.RoleView, librarydomain.RoleEdit:
		return s.d.Store.InTx(ctx, func(r Repo) error {
			if err := r.LockOwner(ctx, owner); err != nil {
				return err
			}
			return r.SetMentionLevel(ctx, owner, level, s.d.Clock.Now())
		})
	default:
		return kernel.Invalid("choose off, view or edit for mentions")
	}
}

// MentionQuestion is private to the owner, including the text around the word.
type MentionQuestion struct {
	Person         Person
	By             library.TraceActor
	Place, Excerpt string
	Remember       bool
	Level          string // set with Remember: what later mentions give
}

func (s *Service) ownerMentions(ctx context.Context, c library.Caller, id string) ([]Mention, error) {
	x, err := s.d.Artifacts.Resolve(ctx, c, id, librarydomain.RoleOwner)
	if err != nil {
		return nil, err
	}
	// Read prompts first: when a prompt supersedes an editor request,
	// the two reads must not show both versions of the same question.
	prompts, err := s.d.Store.OwnerPrompts(ctx, x.Owner(), id)
	if err != nil {
		return nil, err
	}
	rows, err := s.d.Store.ListMentions(ctx, x.Owner(), id)
	return append(prompts, rows...), err
}

// MentionQuestions shows only unresolved invitations to the same people.
func (s *Service) MentionQuestions(ctx context.Context, c library.Caller, id string) ([]MentionQuestion, error) {
	rows, err := s.ownerMentions(ctx, c, id)
	if err != nil {
		return nil, err
	}
	rows = slices.DeleteFunc(rows, func(m Mention) bool { return m.State != mentionAsked })
	out := []MentionQuestion{}
	if len(rows) == 0 { // as usual: nobody's names to read
		return out, nil
	}
	v, err := s.viewer(ctx, c.Account)
	if err != nil {
		return nil, err
	}
	for _, m := range rows {
		w := mentionWork{m: m}
		allowed, err := s.currentMention(ctx, s.d.Store, &w)
		if err != nil {
			return nil, err
		}
		if !allowed {
			continue
		}
		by := m.By
		if m.PromptSeq != 0 {
			by.Kind = "owner"
		}
		q := MentionQuestion{Person: v.person(w.to.person), By: by, Place: m.Place, Excerpt: mention.Quote(m.Excerpt, m.Handle), Remember: m.Remember}
		if m.Remember {
			q.Level = m.Level
		}
		out = append(out, q)
	}
	return out, nil
}

// DecideMention binds a decision to the account the owner was shown, not
// whoever may now have the name. No decision creates a question. Allow is
// remembered for later agent mentions where the question said so (Remember).
func (s *Service) DecideMention(ctx context.Context, c library.Caller, id, person string, allow bool) error {
	return s.decideMention(ctx, c, id, person, mentionWork{deciding: true, allow: allow, remember: allow})
}

// AllowMentionHere allows this one invitation and remembers nobody: what
// Allow means in apps that don't say more.
func (s *Service) AllowMentionHere(ctx context.Context, c library.Caller, id, person string) error {
	return s.decideMention(ctx, c, id, person, mentionWork{deciding: true, allow: true})
}

func (s *Service) decideMention(ctx context.Context, c library.Caller, id, person string, w mentionWork) error {
	rows, err := s.ownerMentions(ctx, c, id)
	if err != nil {
		return err
	}
	for _, m := range rows {
		if string(m.Person) == person && m.State == mentionAsked {
			w.m = m
			return s.matchMention(ctx, &w)
		}
	}
	return missingShare()
}

// A direct invitation, a block or a name change can end a question without
// the decision button. Under the artifact lock, free its place for a new one.
func (s *Service) makeQuestionRoom(ctx context.Context, r Repo, m Mention) (bool, error) {
	rows, err := r.ListMentions(ctx, m.Owner, m.ArtifactID)
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if row.State != mentionAsked {
			continue
		}
		active, err := s.currentMention(ctx, r, &mentionWork{m: row})
		if err != nil {
			return false, err
		}
		if !active {
			row.State, row.Excerpt = mentionRefused, ""
			return true, r.StoreMention(ctx, row)
		}
	}
	return false, nil
}
