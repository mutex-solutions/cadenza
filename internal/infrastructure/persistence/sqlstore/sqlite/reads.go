package sqlite

// This file is the source of postgres/reads.go: `make gen` copies it with
// the package name and import path changed. Edit it here only.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite/db"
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
		out = append(out, library.UpdateRow{ThreadRow: row, Known: int(x.KnownVersion)})
	}
	return out, nil
}

func (a libraryStore) InboxQuestions(ctx context.Context, owner kernel.OwnerID, ids []string) (map[string]library.InboxQuestion, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	query, args := sqlstore.InboxQuestionsSQL(dialect, string(owner), ids)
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
	query, args := sqlstore.MadeBySQL(dialect, string(owner), sessionID, ms(usedSince), ids)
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
func (r *repo) LeftUnread(ctx context.Context, a library.Actor, window int) ([]library.LeftCandidate, error) {
	query, args := sqlstore.LeftUnreadSQL(dialect, string(a.Owner), a.MachineID, a.SessionID, window)
	rows, err := r.read.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "look for unread replies of other sessions")
	}
	defer rows.Close()
	var out []library.LeftCandidate
	for rows.Next() {
		var c library.LeftCandidate
		var created, unpublished, found, sessionCreated, sent int64
		if err := rows.Scan(&c.ThreadID, &c.Title, &c.SessionID, &created, &unpublished, &found, &c.Agent, &c.Cwd, &c.Repo, &sessionCreated,
			&sent, &c.OwnCwd, &c.OwnRepo); err != nil {
			return nil, wrap(err, "scan unread replies of other sessions")
		}
		c.CreatedAt, c.Unpublished, c.Found, c.SessionCreatedAt = tm(created), unpublished != 0, found != 0, tm(sessionCreated)
		if sent != 0 {
			c.Sent = tm(sent)
		}
		out = append(out, c)
	}
	return out, wrap(rows.Err(), "look for unread replies of other sessions")
}
