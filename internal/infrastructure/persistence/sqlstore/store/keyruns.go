package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// aKeyRun names a start in errors.
const aKeyRun = "start with a key"

// keptCommand is what the command column holds, where a command is kept.
type keptCommand struct {
	Argv    []string `json:"argv"`
	Program string   `json:"program"`
	Folder  string   `json:"folder"`
	Cut     bool     `json:"cut,omitempty"`
}

// AddKeyRun stores a start that was just allowed.
func (r *repo) AddKeyRun(ctx context.Context, v keydomain.Run) error {
	command := ""
	if len(v.Argv) > 0 {
		var text strings.Builder
		plain := json.NewEncoder(&text)
		plain.SetEscapeHTML(false) // which would store six bytes for each &
		if err := plain.Encode(keptCommand{v.Argv, v.Program, v.Folder, v.Cut}); err != nil {
			return wrap(err, "write a "+aKeyRun)
		}
		command = strings.TrimSuffix(text.String(), "\n")
	}
	return wrap(r.q.AddKeyRun(ctx, db.AddKeyRunParams{OwnerID: string(v.Owner), RequestID: v.RequestID, Attempt: v.Attempt, Kind: v.Kind,
		Command: command, AuthorizedAt: ms(v.AuthorizedAt)}), "add a "+aKeyRun)
}

// KeyRun is one start.
func (r *repo) KeyRun(ctx context.Context, owner kernel.OwnerID, requestID string, attempt int64) (keydomain.Run, error) {
	v, err := r.q.GetKeyRun(ctx, db.GetKeyRunParams{OwnerID: string(owner), RequestID: requestID, Attempt: attempt})
	if err := notFound(err, aKeyRun); err != nil {
		return keydomain.Run{}, err
	}
	return toKeyRun(v)
}

// SaveKeyReport stores what the computer said of a start.
func (r *repo) SaveKeyReport(ctx context.Context, v keydomain.Run) error {
	n, err := r.q.SaveKeyReport(ctx, db.SaveKeyReportParams{OwnerID: string(v.Owner), RequestID: v.RequestID, Attempt: v.Attempt,
		ReportedAt: ms(v.ReportedAt), Launched: v.Launched, Result: v.Result, Code: int64(v.Code), Reason: v.Reason, Submitted: v.Submitted})
	if err == nil && n != 1 {
		return kernel.NotFound("no such %s", aKeyRun)
	}
	return wrap(err, "save the report of a "+aKeyRun)
}

// KeyStarts is what a request's earlier starts mean for the next one.
func (r *repo) KeyStarts(ctx context.Context, owner kernel.OwnerID, requestID string) (out keydomain.Starts, err error) {
	last, err := r.q.LastKeyRun(ctx, db.LastKeyRunParams{OwnerID: string(owner), RequestID: requestID})
	out.Last, out.Total = last.Attempt, last.Total
	if err != nil {
		return out, wrap(err, "read the last "+aKeyRun)
	}
	first, err := r.firstKeyRuns(ctx, owner, requestID)
	for _, v := range first {
		out.Automatic = out.Automatic || v.Kind == keywire.Automatic
	}
	out.Kept = len(first)
	return out, err
}

// KeyRunListed reports whether v is among the first of its request.
func (r *repo) KeyRunListed(ctx context.Context, v keydomain.Run) (bool, error) {
	first, err := r.firstKeyRuns(ctx, v.Owner, v.RequestID)
	return len(first) < keydomain.MaxKept || first[len(first)-1].Attempt >= v.Attempt, err
}

func (r *repo) firstKeyRuns(ctx context.Context, owner kernel.OwnerID, requestID string) ([]db.FirstKeyRunsRow, error) {
	rows, err := r.q.FirstKeyRuns(ctx, db.FirstKeyRunsParams{OwnerID: string(owner), RequestID: requestID, Kept: keydomain.MaxKept})
	return rows, wrap(err, "read the first starts with a key")
}

// KeyRunCounts count all starts of each request that has any.
func (r *repo) KeyRunCounts(ctx context.Context, owner kernel.OwnerID, requestIDs []string) (map[string]keyuse.RunCounts, error) {
	out := map[string]keyuse.RunCounts{}
	err := r.runsOf(ctx, owner, requestIDs, `SELECT request_id, SUM(CASE WHEN launched THEN 1 ELSE 0 END),
  SUM(CASE WHEN NOT launched AND result <> 'did_not_run' THEN 1 ELSE 0 END),
  SUM(CASE WHEN NOT launched AND result = 'did_not_run' THEN 1 ELSE 0 END)
FROM key_runs WHERE owner_id = $1 AND request_id IN (`, `) GROUP BY request_id`, func(rows *sql.Rows) error {
		var id string
		var n keyuse.RunCounts
		err := rows.Scan(&id, &n.Confirmed, &n.Unknown, &n.DidNotRun)
		out[id] = n
		return err
	})
	return out, err
}

// KeyRuns are the first keydomain.MaxKept starts of each request, with their
// commands or without.
func (r *repo) KeyRuns(ctx context.Context, owner kernel.OwnerID, requestIDs []string, commands bool) (map[string][]keydomain.Run, error) {
	out := map[string][]keydomain.Run{}
	const rest = `authorized_at, reported_at, launched, result, code, reason, submitted`
	command := `'' AS command`
	if commands {
		command = `command`
	}
	err := r.runsOf(ctx, owner, requestIDs, `SELECT owner_id, request_id, attempt, kind, command, `+rest+` FROM (
SELECT owner_id, request_id, attempt, kind, `+command+`, `+rest+`, ROW_NUMBER() OVER (PARTITION BY request_id ORDER BY attempt) AS place FROM key_runs WHERE owner_id = $1 AND request_id IN (`,
		`)) AS f WHERE place <= `+strconv.Itoa(keydomain.MaxKept)+` ORDER BY request_id, attempt`, func(rows *sql.Rows) error {
			var v db.KeyRun
			if err := rows.Scan(&v.OwnerID, &v.RequestID, &v.Attempt, &v.Kind, &v.Command, &v.AuthorizedAt, &v.ReportedAt, &v.Launched, &v.Result,
				&v.Code, &v.Reason, &v.Submitted); err != nil {
				return err
			}
			run, err := toKeyRun(v)
			out[v.RequestID] = append(out[v.RequestID], run)
			return err
		})
	return out, err
}

// runsOf reads a query about the starts of these requests: before and after
// stand around the places of their ids.
func (r *repo) runsOf(ctx context.Context, owner kernel.OwnerID, requestIDs []string, before, after string, scan func(*sql.Rows) error) error {
	if len(requestIDs) == 0 {
		return nil
	}
	places, args := make([]string, len(requestIDs)), []any{string(owner)}
	for i, id := range requestIDs {
		places[i] = "$" + strconv.Itoa(i+2)
		args = append(args, id)
	}
	rows, err := r.read.QueryContext(ctx, before+strings.Join(places, ", ")+after, args...)
	if err != nil {
		return wrap(err, "read starts with a key")
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return wrap(err, "read a "+aKeyRun)
		}
	}
	return wrap(rows.Err(), "read starts with a key")
}

func toKeyRun(v db.KeyRun) (keydomain.Run, error) {
	var c keptCommand
	if v.Command != "" {
		if err := json.Unmarshal([]byte(v.Command), &c); err != nil {
			return keydomain.Run{}, wrap(err, "read the command of a "+aKeyRun)
		}
	}
	return keydomain.Run{Owner: kernel.OwnerID(v.OwnerID), RequestID: v.RequestID, Attempt: v.Attempt, Kind: v.Kind, Argv: c.Argv, Program: c.Program,
		Folder: c.Folder, Cut: c.Cut, AuthorizedAt: tm(v.AuthorizedAt), ReportedAt: tmOrZero(v.ReportedAt), Launched: v.Launched, Result: v.Result,
		Code: int(v.Code), Reason: v.Reason, Submitted: v.Submitted}, nil
}
