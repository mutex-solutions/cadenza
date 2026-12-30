package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func (r *repo) MentionPreviousPost(ctx context.Context, p *library.Post) (*library.Post, error) {
	prev, err := r.q.MentionPreviousPost(ctx, db.MentionPreviousPostParams{OwnerID: string(p.Owner), ThreadID: p.ThreadID, Seq: int64(p.Seq)})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, wrap(err, "read previous version")
	}
	return r.withAttachments(ctx, prev)
}

func (r *repo) QueueMention(ctx context.Context, m library.Mention) error {
	return wrap(r.q.QueueMention(ctx, db.QueueMentionParams{OwnerID: string(m.Owner), ArtifactID: m.ArtifactID, FirstPlace: m.Place,
		DraftSeq: m.DraftSeq, ByKind: m.By.Kind, ByID: m.By.ID, HandleText: m.Handle, Excerpt: m.Excerpt, CreatedAt: ms(m.At)}), "queue a mention")
}

func (r *repo) MentionsWaiting(ctx context.Context, writer kernel.OwnerID) (int, error) {
	// Saves already hold their artifacts, sometimes without an account lock.
	// Use a separate two-key namespace, never LockOwner here. Count in the
	// next statement so its snapshot includes the previous writer's commit.
	if r.tx != nil && r.dialect == sqlstore.Postgres {
		const queueClass = 0x63616403 // "cad" + 3
		if _, err := r.tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1::int, hashtext($2))", queueClass, string(writer)); err != nil {
			return 0, wrap(err, "lock the writer's waiting names")
		}
	}
	n, err := r.q.MentionsWaiting(ctx, string(writer))
	return int(n), wrap(err, "count the names that wait")
}

func mentionAuthor(kind, id, owner string) library.TraceActor {
	by := library.TraceActor{Kind: kind, ID: id}
	if kind == librarydomain.ActorAgent {
		by.ForPerson = kernel.OwnerID(owner)
	}
	return by
}

func (r *repo) PendingMentions(ctx context.Context, turn sharing.MentionTurn) ([]sharing.PendingMention, error) {
	query, args := sqlstore.PendingMentionsSQL(r.dialect, turn)
	rows, err := r.read.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "load mentions")
	}
	defer rows.Close()
	out := []sharing.PendingMention{}
	for rows.Next() {
		var m db.MentionAsk
		if err := rows.Scan(&m.Seq, &m.OwnerID, &m.ArtifactID, &m.FirstPlace, &m.ByKind, &m.ByID, &m.HandleText, &m.Excerpt, &m.NameSeq,
			&m.LevelAtSave, &m.CreatedAt); err != nil {
			return nil, wrap(err, "load a mention")
		}
		out = append(out, pendingMention(m))
	}
	return out, wrap(rows.Err(), "load mentions")
}

func (r *repo) EarlierMentions(ctx context.Context, seq int64) ([]sharing.PendingMention, error) {
	rows, err := r.q.EarlierMentions(ctx, seq)
	if err != nil {
		return nil, wrap(err, "load earlier mentions")
	}
	out := make([]sharing.PendingMention, 0, len(rows))
	for _, m := range rows {
		out = append(out, pendingMention(m))
	}
	return out, nil
}

func (r *repo) ClaimMention(ctx context.Context, seq int64) (bool, error) {
	n, err := r.q.ClaimMention(ctx, seq)
	return n == 1, wrap(err, "claim a mention")
}

func (r *repo) MarkMentionMember(ctx context.Context, seq int64) error {
	return wrap(r.q.MarkMentionMember(ctx, seq), "record a mention of a member")
}

// KeepOwnerPrompt restores only the excerpt a private question needs.
func (r *repo) KeepOwnerPrompt(ctx context.Context, seq int64, excerpt string) error {
	return wrap(r.q.KeepOwnerPrompt(ctx, db.KeepOwnerPromptParams{Seq: seq, Excerpt: excerpt}), "keep invitation prompt")
}

// ClearOwnerPrompt leaves unmatched and still queued words alone.
func (r *repo) ClearOwnerPrompt(ctx context.Context, owner kernel.OwnerID, id, handle string) error {
	return wrap(r.q.ClearOwnerPrompt(ctx, db.ClearOwnerPromptParams{OwnerID: string(owner), ArtifactID: id, HandleText: handle}), "close invitation prompt")
}

// OwnerPrompts excludes names assigned after the author wrote them.
func (r *repo) OwnerPrompts(ctx context.Context, owner kernel.OwnerID, id string) ([]sharing.Mention, error) {
	rows, err := r.q.OwnerPrompts(ctx, db.OwnerPromptsParams{OwnerID: string(owner), ArtifactID: id})
	if err != nil {
		return nil, wrap(err, "read invitation prompts")
	}
	out := make([]sharing.Mention, 0, len(rows))
	for _, row := range rows {
		j := pendingMention(row.MentionAsk)
		out = append(out, sharing.Mention{Mention: j.Mention, Person: kernel.OwnerID(row.PersonID), State: "asked", PromptSeq: j.Seq})
	}
	return out, nil
}

func (r *repo) ForgetMention(ctx context.Context, seq int64) error {
	return wrap(r.q.ForgetMention(ctx, seq), "forget a mention")
}

func (r *repo) ExpireMentions(ctx context.Context, before time.Time) error {
	return wrap(r.q.ExpireMentions(ctx, ms(before)), "expire mentions")
}

func (r *repo) MentionNameChanged(ctx context.Context, person kernel.OwnerID, seq int64) (bool, error) {
	n, err := r.q.MentionNameChanged(ctx, db.MentionNameChangedParams{OwnerID: string(person), Seq: seq})
	return n != 0, wrap(err, "check when the name was taken")
}

func (r *repo) MentionStanding(ctx context.Context, owner, person kernel.OwnerID, seq int64) (sharing.MentionStanding, error) {
	state, err := r.q.MentionStanding(ctx, db.MentionStandingParams{SeqAtSave: seq, OwnerID: string(owner), PersonID: string(person)})
	return sharing.MentionStanding{Known: state == "known", Settled: state == "settled"}, wrap(err, "check who is known to the owner")
}

func (r *repo) ListMentions(ctx context.Context, owner kernel.OwnerID, id string) ([]sharing.Mention, error) {
	rows, err := r.q.ListMentions(ctx, db.ListMentionsParams{OwnerID: string(owner), ArtifactID: id})
	if err != nil {
		return nil, wrap(err, "list mentions")
	}
	out := make([]sharing.Mention, 0, len(rows))
	for _, m := range rows {
		out = append(out, sharing.Mention{Remember: m.ByKind == librarydomain.ActorAgent && m.AgentLevel != "off", Person: kernel.OwnerID(m.PersonID), State: m.State, Level: m.AgentLevel, InvitedAt: tmOrZero(m.InvitedAt),
			Mention: library.Mention{Owner: owner, ArtifactID: id, Place: m.FirstPlace,
				By: mentionAuthor(m.ByKind, m.ByID, m.OwnerID), Handle: m.HandleText, Excerpt: m.Excerpt, At: tm(m.CreatedAt)}})
	}
	return out, nil
}

func (r *repo) StoreMention(ctx context.Context, m sharing.Mention) error {
	return wrap(r.q.StoreMention(ctx, db.StoreMentionParams{OwnerID: string(m.Owner), ArtifactID: m.ArtifactID, FirstPlace: m.Place, PersonID: string(m.Person),
		ByKind: m.By.Kind, ByID: m.By.ID, HandleText: m.Handle, Excerpt: m.Excerpt,
		State: m.State, CreatedAt: ms(m.At), InvitedAt: msOrZero(m.InvitedAt)}), "remember a mention")
}

func (r *repo) MentionSettings(ctx context.Context, owner kernel.OwnerID) (sharing.MentionSettings, error) {
	rows, err := r.q.MentionSettings(ctx, string(owner))
	out := sharing.MentionSettings{Level: librarydomain.RoleView}
	for _, row := range rows {
		out.Level = row.Level
		if row.PersonID != "" {
			out.Allowed = append(out.Allowed, sharing.MentionPermission{ID: row.PersonID, Handle: row.Handle, Name: kernel.CleanName(row.Name)})
		}
	}
	return out, wrap(err, "read mention permissions")
}

func (r *repo) ForgetMentionPermission(ctx context.Context, owner, person kernel.OwnerID) error {
	return wrap(r.q.ForgetMentionPermission(ctx, db.ForgetMentionPermissionParams{OwnerID: string(owner), PersonID: string(person)}), "forget mention permission")
}

func (r *repo) WithdrawMention(ctx context.Context, owner, person kernel.OwnerID) error {
	return wrap(r.q.WithdrawMention(ctx, db.WithdrawMentionParams{OwnerID: string(owner), PersonID: string(person)}), "withdraw mention permission")
}

func (r *repo) AllowMentions(ctx context.Context, owner, person kernel.OwnerID) error {
	if err := r.q.CloseAgentQuestionsAbout(ctx, db.CloseAgentQuestionsAboutParams{OwnerID: string(owner), PersonID: string(person)}); err != nil {
		return wrap(err, "close other questions about a person")
	}
	return wrap(r.q.AllowMentions(ctx, db.AllowMentionsParams{OwnerID: string(owner), PersonID: string(person)}), "remember mention permission")
}

func (r *repo) MentionLevel(ctx context.Context, owner kernel.OwnerID) (string, error) {
	level, err := r.q.MentionLevel(ctx, string(owner))
	if errors.Is(err, sql.ErrNoRows) {
		return librarydomain.RoleView, nil
	}
	return level, wrap(err, "read mention settings")
}

func (r *repo) SetMentionLevel(ctx context.Context, owner kernel.OwnerID, level string, at time.Time) error {
	return wrap(r.q.SetMentionLevel(ctx, db.SetMentionLevelParams{OwnerID: string(owner), Level: level, UpdatedAt: ms(at)}), "set mention settings")
}

func pendingMention(m db.MentionAsk) sharing.PendingMention {
	return sharing.PendingMention{Seq: m.Seq, NameSeq: m.NameSeq, Level: m.LevelAtSave,
		Mention: library.Mention{Owner: kernel.OwnerID(m.OwnerID), ArtifactID: m.ArtifactID, Place: m.FirstPlace,
			By: mentionAuthor(m.ByKind, m.ByID, m.OwnerID), Handle: m.HandleText, Excerpt: m.Excerpt, At: tm(m.CreatedAt)}}
}

func (r *repo) AgentPostMentions(ctx context.Context, a library.Actor, post library.ShowOutput) ([]sharing.PostMention, error) {
	rows, err := r.q.AgentPostMentions(ctx, db.AgentPostMentionsParams{OwnerID: string(a.Owner), ArtifactID: post.ThreadID, FirstPlace: post.PostID, ByID: a.SessionID})
	if err != nil {
		return nil, wrap(err, "read mentions on a post")
	}
	out := make([]sharing.PostMention, 0, len(rows))
	for _, row := range rows {
		out = append(out, sharing.PostMention{PendingMention: pendingMention(row.MentionAsk), Recipient: kernel.OwnerID(row.Recipient),
			Pending: row.MentionAsk.Pending, Decision: row.Decision, AlreadyIn: row.MentionAsk.AlreadyIn})
	}
	return out, nil
}
