package store

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// ListSharedOriginals reads on the read pool, outside any transaction.
func (a sharingStore) ListSharedOriginals(ctx context.Context, person, from kernel.OwnerID, now time.Time, limit int) ([]sharing.SharedOriginal, error) {
	query, args := sqlstore.SharedOriginalsSQL(a.s.dialect, string(person), string(from), now, limit)
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "list the artifacts shared with you")
	}
	defer rows.Close()
	var out []sharing.SharedOriginal
	for rows.Next() {
		var o sharing.SharedOriginal
		var owner string
		var received, updated int64
		if err := rows.Scan(&o.ArtifactID, &owner, &o.Role, &o.State, &o.Title, &o.Kind, &received, &updated, &o.LinkID); err != nil {
			return nil, wrap(err, "read an artifact shared with you")
		}
		o.Owner, o.ReceivedAt, o.UpdatedAt = kernel.OwnerID(owner), tm(received), tm(updated)
		out = append(out, o)
	}
	return out, wrap(rows.Err(), "list the artifacts shared with you")
}

// originalRows are the artifacts of other people for one page of the library.
func (a libraryStore) originalRows(ctx context.Context, person kernel.OwnerID, q library.PageQuery) ([]library.PageRow, error) {
	if !sqlstore.OriginalsFit(q.Filter) {
		return nil, nil
	}
	query, args := sqlstore.OriginalPageSQL(a.s.dialect, string(person), q)
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "list the artifacts shared with you")
	}
	defer rows.Close()
	var out []library.PageRow
	for rows.Next() {
		r := library.PageRow{From: &library.SharedBy{}}
		var created, updated int64
		var unread bool
		if err := rows.Scan(&r.ID, &r.From.ID, &r.Title, &r.Status, &r.NextSeq, &created, &updated, &r.Posts, &r.QuestionPosts, &r.OpenQuestions,
			&r.Kind, &r.Thread.Summary, &r.Agent, &r.Role, &r.From.Handle, &r.From.Name, &r.Starred, &r.NeedsYou, &unread); err != nil {
			return nil, wrap(err, "read an artifact shared with you")
		}
		r.Owner, r.Author = kernel.OwnerID(r.From.ID), permissiondomain.AuthorShared
		r.CreatedAt, r.UpdatedAt = tm(created), tm(updated)
		if !unread {
			r.ReadAt = r.UpdatedAt
		}
		out = append(out, r)
	}
	return out, wrap(rows.Err(), "list the artifacts shared with you")
}

// countOriginals adds the artifacts of other people to the library's counts,
// when they are asked for.
func (a libraryStore) countOriginals(ctx context.Context, person kernel.OwnerID, f library.Filter, to []library.CountRow) ([]library.CountRow, error) {
	if !f.Originals {
		return to, nil
	}
	query, args := sqlstore.OriginalCountSQL(a.s.dialect, string(person), f)
	c := library.CountRow{Author: permissiondomain.AuthorShared}
	var kept int64
	if err := a.s.p.QueryRowContext(ctx, query, args...).Scan(&c.Total, &c.NeedsYou, &c.Starred, &kept); err != nil {
		return nil, wrap(err, "count the artifacts shared with you")
	}
	if c.Total == 0 {
		return to, nil
	}
	c.Matching, c.MatchingNeedsYou = sqlstore.SplitKept(kept)
	return append(to, c), nil
}

// SharedAgents reads on the read pool.
func (a libraryStore) SharedAgents(ctx context.Context, person kernel.OwnerID) ([]string, error) {
	query, args := sqlstore.OriginalAgentsSQL(a.s.dialect, string(person))
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "list the agents of the artifacts shared with you")
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var agent string
		if err := rows.Scan(&agent); err != nil {
			return nil, wrap(err, "read an agent")
		}
		out = append(out, agent)
	}
	return out, wrap(rows.Err(), "list the agents of the artifacts shared with you")
}
