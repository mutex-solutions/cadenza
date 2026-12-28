package store

import (
	"context"
	"database/sql"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// What an agent session may see or read (sqlstore/agent_sql.go).

func (r *repo) AgentList(ctx context.Context, v permissiondomain.Viewer, limit int) ([]library.ThreadRow, error) {
	query, args := sqlstore.AgentListSQL(r.dialect, v, limit)
	return r.agentRows(ctx, query, args)
}

func (r *repo) Continuable(ctx context.Context, v permissiondomain.Viewer, limit int) ([]library.ThreadRow, error) {
	query, args := sqlstore.ContinuableSQL(r.dialect, v, limit)
	return r.agentRows(ctx, query, args)
}

func (r *repo) agentRows(ctx context.Context, query string, args []any) ([]library.ThreadRow, error) {
	rows, err := r.read.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "list an agent's artifacts")
	}
	defer rows.Close()
	var out []library.ThreadRow
	for rows.Next() {
		row, err := scanAgentRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, wrap(rows.Err(), "list an agent's artifacts")
}

// scanAgentRow reads the columns of agentRow, and those after them into more.
func scanAgentRow(rows *sql.Rows, more ...any) (library.ThreadRow, error) {
	var x db.GetThreadRowRow
	var latest int
	to := []any{&x.ID, &x.OwnerID, &x.SessionID, &x.MachineID, &x.Title, &x.Status, &x.NextSeq, &x.CreatedAt, &x.UpdatedAt, &x.ReadAt, &x.Author,
		&x.Kind, &x.Unpublished, &x.Summary, &x.MachineName, &x.Agent, &x.PostCount, &x.OpenQuestions, &latest}
	if err := rows.Scan(append(to, more...)...); err != nil {
		return library.ThreadRow{}, wrap(err, "read an agent's artifact")
	}
	row := toRow(x)
	row.LatestVersion = latest
	return row, nil
}

func (r *repo) InboxState(ctx context.Context, v permissiondomain.Viewer) (int64, bool, error) {
	query, args := sqlstore.InboxStateSQL(r.dialect, v)
	rows, err := r.read.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, false, wrap(err, "read inbox state")
	}
	defer rows.Close()
	var acked, updates int64
	for rows.Next() {
		if err := rows.Scan(&acked, &updates); err != nil {
			return 0, false, wrap(err, "read inbox state")
		}
	}
	return acked, updates != 0, wrap(rows.Err(), "read inbox state")
}

func (r *repo) ArtifactUpdates(ctx context.Context, v permissiondomain.Viewer, limit int) ([]library.UpdateRow, error) {
	query, args := sqlstore.AgentUpdatesSQL(r.dialect, v, limit)
	rows, err := r.read.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "list artifact updates")
	}
	defer rows.Close()
	var out []library.UpdateRow
	for rows.Next() {
		var u library.UpdateRow
		var author, agent string
		if u.ThreadRow, err = scanAgentRow(rows, &u.Known, &author, &agent, &u.RestoredFrom, &u.AuthorHandle); err != nil {
			return nil, err
		}
		u.VersionAuthor, u.ByAgent = kernel.OwnerID(author), agent != ""
		out = append(out, u)
	}
	return out, wrap(rows.Err(), "list artifact updates")
}

// FileThreads is a page of the threads that hold a file.
func (r *repo) FileThreads(ctx context.Context, v permissiondomain.Viewer, sha256, after string, limit int) ([]library.Thread, error) {
	query, args := sqlstore.FileThreadsSQL(r.dialect, v, sha256, after, limit)
	rows, err := r.read.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err, "find a file's threads")
	}
	defer rows.Close()
	var out []library.Thread
	for rows.Next() {
		var t library.Thread
		if err := rows.Scan(&t.ID, &t.Owner, &t.SessionID, &t.MachineID, &t.Author, &t.Unpublished); err != nil {
			return nil, wrap(err, "read a file's thread")
		}
		out = append(out, t)
	}
	return out, wrap(rows.Err(), "find a file's threads")
}

// policyRows reads what decides v's reads of the artifacts, in one query.
func (r *repo) policyRows(ctx context.Context, v permissiondomain.Viewer, ids []string) ([]db.PolicyRowsRow, error) {
	if len(ids) <= 1 {
		return r.q.PolicyRows(ctx, db.PolicyRowsParams{OwnerID: string(v.Owner), ArtifactID: strings.Join(ids, ""), SessionID: v.SessionID, MachineID: v.MachineID})
	}
	query, args := sqlstore.PolicyRowsSQL(r.dialect, v, ids)
	rows, err := r.read.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []db.PolicyRowsRow
	for rows.Next() {
		var x db.PolicyRowsRow
		if err := rows.Scan(&x.Kind, &x.ArtifactID, &x.ID, &x.Rule, &x.Subject, &x.Origin, &x.RequestID, &x.Num, &x.CanEdit); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
