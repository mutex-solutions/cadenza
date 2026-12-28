package sharing

import (
	"context"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
)

// Keep only the latest prompt. Close a pending request without granting
// agent permission. Leave completed decisions and their receipts alone. Who
// blocked the owner is asked about as anybody is: ask then delivers nothing.
func (w *mentionWork) askOwner(ctx context.Context, r Repo, rec *recorder, rows []Mention, now time.Time) error {
	m := w.m
	for _, row := range rows {
		if row.Person == m.Person && row.State == mentionAsked {
			row.State, row.Excerpt = mentionRefused, ""
			if err := r.StoreMention(ctx, row); err != nil {
				return err
			}
		}
	}
	if err := r.ClearOwnerPrompt(ctx, m.Owner, m.ArtifactID, m.Handle); err != nil {
		return err
	}
	w.m.PromptSeq = w.job.Seq
	if err := r.KeepOwnerPrompt(ctx, w.m.PromptSeq, m.Excerpt); err != nil {
		return err
	}
	return rec.add(ctx, m.Owner, sharingdomain.EventSharingChanged, m.ArtifactID, m.ArtifactID, now)
}

// Recheck the exact prompt under both account locks and the artifact lock.
// A direct invitation, another decision, or expiry may have closed it.
func (s *Service) confirmOwnerPrompt(ctx context.Context, r Repo, rec *recorder, w *mentionWork) error {
	m := w.m
	prompts, err := r.OwnerPrompts(ctx, m.Owner, m.ArtifactID)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(prompts, func(p Mention) bool { return p.PromptSeq == m.PromptSeq && p.Person == m.Person }) {
		return missingShare()
	}
	if err := r.ForgetMention(ctx, m.PromptSeq); err != nil {
		return err
	}
	now := s.d.Clock.Now()
	if w.allow {
		ok, err := s.currentMention(ctx, r, w)
		if err != nil {
			return err
		}
		if ok {
			return s.inviteMention(ctx, r, rec, w, librarydomain.RoleView, now)
		}
	}
	return rec.add(ctx, m.Owner, sharingdomain.EventSharingChanged, m.ArtifactID, m.ArtifactID, now)
}
