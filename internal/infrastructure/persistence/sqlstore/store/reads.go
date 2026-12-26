package store

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func (r *repo) TakeBackReply(ctx context.Context, owner kernel.OwnerID, id string) (bool, error) {
	n, err := r.q.DeleteUndeliveredReply(ctx, db.DeleteUndeliveredReplyParams{OwnerID: string(owner), ID: id})
	return n > 0, wrap(err, "take back reply")
}

func (r *repo) MarkReplyDelivered(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) (bool, error) {
	n, err := r.q.MarkReplyDelivered(ctx, db.MarkReplyDeliveredParams{OwnerID: string(owner), ID: id, DeliveredAt: nullMS(&at)})
	return n > 0, wrap(err, "mark reply delivered")
}

func (r *repo) RecordRead(ctx context.Context, owner kernel.OwnerID, sessionID string, v library.ReadVersion, at time.Time) error {
	return wrap(r.q.RecordRead(ctx, db.RecordReadParams{OwnerID: string(owner), SessionID: sessionID, ArtifactID: v.ArtifactID,
		Version: int64(v.Version), UpdatedAt: ms(at)}), "record read")
}

func (r *repo) InboxState(ctx context.Context, owner kernel.OwnerID, sessionID string) (int64, bool, error) {
	st, err := r.q.InboxState(ctx, db.InboxStateParams{OwnerID: string(owner), SessionID: sessionID})
	return st.AckedSeq, st.Updates != 0, wrap(err, "read inbox state")
}

func (r *repo) ArtifactUpdates(ctx context.Context, owner kernel.OwnerID, sessionID string, limit int) ([]library.UpdateRow, error) {
	return r.ArtifactUpdatesPage(ctx, owner, sessionID, 0, limit)
}

func (r *repo) ArtifactUpdatesPage(ctx context.Context, owner kernel.OwnerID, sessionID string, offset, limit int) ([]library.UpdateRow, error) {
	rs, err := r.q.ArtifactUpdates(ctx, db.ArtifactUpdatesParams{OwnerID: string(owner), SessionID: sessionID, RowOffset: int64(offset), RowLimit: int64(limit)})
	if err != nil {
		return nil, wrap(err, "list artifact updates")
	}
	out := make([]library.UpdateRow, 0, len(rs))
	for _, x := range rs {
		row := toRow(db.GetThreadRowRow{ID: x.ID, OwnerID: x.OwnerID, SessionID: x.SessionID, MachineID: x.MachineID, Title: x.Title,
			Status: x.Status, NextSeq: x.NextSeq, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt, ReadAt: x.ReadAt, Author: x.Author,
			Kind: x.Kind, Unpublished: x.Unpublished, Summary: x.Summary, MachineName: x.MachineName, Agent: x.Agent, PostCount: x.PostCount, OpenQuestions: x.OpenQuestions})
		row.LatestVersion = int(x.LatestVersion)
		out = append(out, library.UpdateRow{ThreadRow: row, Known: int(x.KnownVersion), VersionAuthor: kernel.OwnerID(x.AuthorID),
			AuthorHandle: x.Handle, ByAgent: x.AuthorAgent != "", RestoredFrom: int(x.RestoredFrom)})
	}
	return out, nil
}

func (a libraryStore) InboxQuestions(ctx context.Context, owner kernel.OwnerID, ids []string) (map[string]library.InboxQuestion, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	query, args := sqlstore.InboxQuestionsSQL(a.s.dialect, string(owner), ids)
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "read inbox questions")
	}
	defer rows.Close()
	out := make(map[string]library.InboxQuestion, len(ids))
	for rows.Next() {
		var id string
		var q library.InboxQuestion
		var details string
		if err := rows.Scan(&id, &q.Text, &details, &q.FirstAnswerSeq); err != nil {
			return nil, wrap(err, "scan inbox question")
		}
		detail, err := fromJSON[library.QuestionDetail](details)
		if err != nil {
			return nil, kernel.Internal(err, "decode question details")
		}
		q.Key = detail.Key
		out[id] = q
	}
	return out, wrap(rows.Err(), "read inbox questions")
}

// MadeBy reads which of ids the session made and, when it made any, whether
// it is live, in the transaction when there is one.
func (r *repo) MadeBy(ctx context.Context, owner kernel.OwnerID, sessionID string, ids []string, usedSince time.Time) (map[string]bool, bool, error) {
	if len(ids) == 0 {
		return nil, false, nil
	}
	query, args := sqlstore.MadeBySQL(r.dialect, string(owner), sessionID, ms(usedSince), ids)
	rows, err := r.read.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, wrap(err, "read the session's own artifacts")
	}
	defer rows.Close()
	out := make(map[string]bool, len(ids))
	var live int64
	for rows.Next() {
		var id string
		if err := rows.Scan(&id, &live); err != nil {
			return nil, false, wrap(err, "scan the session's own artifacts")
		}
		out[id] = true
	}
	return out, live > 0, wrap(rows.Err(), "read the session's own artifacts")
}

// LeftUnread reads what an empty inbox looks through (sqlstore.LeftUnreadSQL).
func (r *repo) LeftUnread(ctx context.Context, a library.Actor, sessions int) (library.LeftUnread, error) {
	var out library.LeftUnread
	query, args := sqlstore.LeftUnreadSQL(r.dialect, string(a.Owner), a.MachineID, a.Agent, sessions)
	rows, err := r.read.QueryContext(ctx, query, args...)
	if err != nil {
		return out, wrap(err, "look for unread replies of other sessions")
	}
	defer rows.Close()
	known, at := map[string]bool{}, map[[2]string]int{}
	for rows.Next() {
		var started, asked, made, changed, hidden, sent int64
		var s library.LeftSession
		var w library.LeftReply
		art := &w.Artifact
		if err := rows.Scan(&s.ID, &s.Cwd, &s.Repo, &started, &asked, &art.ID, &w.Title, &art.Author, &w.Kind, &art.MachineID, &art.SessionID,
			&made, &changed, &hidden, &sent); err != nil {
			return out, wrap(err, "scan unread replies of other sessions")
		}
		s.StartedAt = tm(started)
		if asked != 0 {
			s.AskedAt = tm(asked)
		}
		if !known[s.ID] {
			known[s.ID] = true
			out.Sessions = append(out.Sessions, s)
		}
		if art.ID == "" {
			continue
		}
		// One entry for a session and an artifact, with its latest reply.
		if i, ok := at[[2]string{s.ID, art.ID}]; ok {
			if x := tm(sent); x.After(out.Waiting[i].Sent) {
				out.Waiting[i].Sent = x
			}
			continue
		}
		art.Owner, art.CreatedAt, art.Unpublished = a.Owner, tm(made), hidden != 0
		w.For, w.ChangedAt, w.Sent = s, tm(changed), tm(sent)
		at[[2]string{s.ID, art.ID}] = len(out.Waiting)
		out.Waiting = append(out.Waiting, w)
	}
	return out, wrap(rows.Err(), "look for unread replies of other sessions")
}
