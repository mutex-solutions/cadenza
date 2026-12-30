package sqlstore

import (
	"context"
	"database/sql"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
)

// What people closed for themselves: a copy or a page they turned down or took
// out of their library, and an address that wants no invitations.

// CopyAnswer is where a copy, or a public page they were told about, stands
// for one person.
type CopyAnswer struct {
	Copy    string `json:"copy"`
	Person  string `json:"person"`
	State   string `json:"state"`
	Prev    string `json:"prev,omitempty"` // what Undo goes back to
	Page    bool   `json:"page,omitempty"`
	Updated int64  `json:"-"`
}

// Seen is whether it is in the person's library or waits for their answer.
func (a CopyAnswer) Seen() bool {
	return (&sharingdomain.Recipient{State: a.State}).Visible()
}

// InviteStop is an address nobody here may invite. Nothing else names it: it
// needs no account, so its address is kept as it is.
type InviteStop struct {
	Email string `json:"email"`
	At    int64  `json:"at"`
	Lift  bool   `json:"-"` // the address allowed invitations again
}

func hasTable(ctx context.Context, q Querier, d Dialect, table string) (bool, error) {
	cols, err := Columns(ctx, q, d, table)
	return len(cols) > 0, err
}

func readAnswers(ctx context.Context, q Querier, d Dialect, out *OpenThings) error {
	for _, table := range []string{"copy_recipients", "shared_pages"} {
		if there, err := hasTable(ctx, q, d, table); err != nil {
			return err
		} else if !there {
			continue // shared_pages came with 0069
		}
		err := eachRow(ctx, q, `SELECT r.copy_id, r.person_id, r.state, r.prev_state, r.updated_at FROM `+table+` r
			JOIN copies c ON c.id = r.copy_id WHERE c.removed_at IS NULL ORDER BY r.copy_id, r.person_id`, nil, func(rows *sql.Rows) error {
			a := CopyAnswer{Page: table == "shared_pages"}
			err := rows.Scan(&a.Copy, &a.Person, &a.State, &a.Prev, &a.Updated)
			out.Answers = append(out.Answers, a)
			return err
		})
		if err != nil {
			return Fault(err, "read what is in people's libraries")
		}
	}
	return nil
}

func closeAnswers(picked OpenThings, now int64, d Dialect, run func(string, ...any) error) error {
	if err := closeStops(picked, run); err != nil {
		return err
	}
	for _, a := range picked.Answers {
		if err := closeAnswer(a, now, d, run); err != nil {
			return err
		}
	}
	return nil
}

// closeAnswer puts the answer back. Who was taken out of a copy they first
// opened after the backup has no row in it, and its link would let them in again.
func closeAnswer(a CopyAnswer, now int64, d Dialect, run func(string, ...any) error) error {
	if a.Page {
		return run(bind(d, `UPDATE shared_pages SET state = ?, prev_state = ?, updated_at = ? WHERE copy_id = ? AND person_id = ?`), a.State, a.Prev, now, a.Copy, a.Person)
	}
	return run(bind(d, `INSERT INTO copy_recipients (copy_id, person_id, state, prev_state, opened_at, created_at, updated_at) VALUES (?, ?, ?, ?, 0, ?, ?)
		ON CONFLICT (copy_id, person_id) DO UPDATE SET state = excluded.state, prev_state = excluded.prev_state, updated_at = excluded.updated_at`),
		a.Copy, a.Person, a.State, a.Prev, now, now)
}

func readStops(ctx context.Context, q Querier, out *OpenThings) error {
	err := eachRow(ctx, q, `SELECT email, created_at FROM invite_stops ORDER BY email`, nil, func(rows *sql.Rows) error {
		var s InviteStop
		err := rows.Scan(&s.Email, &s.At)
		out.Stops = append(out.Stops, s)
		return err
	})
	if err == nil {
		err = eachRow(ctx, q, `SELECT value FROM settings WHERE key='stops_closed_for'`, nil, func(rows *sql.Rows) error {
			return rows.Scan(&out.StopsClosedFor)
		})
	}
	if err != nil {
		return Fault(err, "read which addresses want no invitations")
	}
	return nil
}

func closeStops(picked OpenThings, run func(string, ...any) error) error {
	for _, s := range picked.Stops {
		var err error
		if s.Lift {
			err = run(`DELETE FROM invite_stops WHERE email=$1`, s.Email)
		} else {
			err = run(`INSERT INTO invite_stops (email,created_at) VALUES ($1,$2) ON CONFLICT (email) DO NOTHING`, s.Email, s.At)
		}
		if err != nil {
			return err
		}
	}
	if picked.StopsClosedFor == "" {
		return nil
	}
	return run(`INSERT INTO settings(key,value) VALUES ('stops_closed_for',$1)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, picked.StopsClosedFor)
}
